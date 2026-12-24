// Package auth signs users in (OIDC, or the dev login for local development), keeps their
// sessions and guards the API (docs/api.md, Auth).
package auth

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/config"
	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

const (
	// SessionCookie is the name of the session cookie.
	SessionCookie = "bee_session"
	// DevIssuer is the issuer recorded for users of the dev login.
	DevIssuer = "dev"
)

// DemoUser is a person of the demo data (internal/seed), a user of the dev login.
type DemoUser struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// DemoUsers are the people `beeproject seed` creates.
var DemoUsers = []DemoUser{
	{"Olga Meier", "olga@example.org"},
	{"Jonas Meier", "jonas@example.org"},
	{"Pia Sommer", "pia@example.org"},
}

// Service holds the sign-in flows and the session middleware.
type Service struct {
	cfg   *config.Config
	store *store.Store
	log   *slog.Logger

	oidcMu sync.Mutex
	oidc   *oidcClient // set on first use, see oidc.go
	// The last failed discovery, see client.
	oidcErr   error
	oidcErrAt time.Time
}

// New returns the auth service. The OIDC issuer is contacted on the first sign-in, not here,
// so the server starts even while the identity provider is down.
func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Service {
	if cfg.DevAuth {
		log.Warn("!!! BEE_DEV_AUTH is on: anyone who reaches this server can sign in as anyone, without a password. " +
			"For local development only. Never enable it on a reachable instance. !!!")
	}
	return &Service{cfg: cfg, store: st, log: log}
}

// EndDevSessions ends the sessions of dev-login users when the dev login is off: they were opened
// without any proof of identity and would otherwise live on for up to 30 days.
func (s *Service) EndDevSessions(ctx context.Context) error {
	if s.cfg.DevAuth {
		return nil
	}
	n, err := s.store.DeleteSessionsOfIssuer(ctx, DevIssuer)
	if err == nil && n > 0 {
		s.log.Warn("ended sessions of the dev login, which is off now", "sessions", n)
	}
	return err
}

// Register adds the /auth/* routes to the mux.
func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/config", s.handleConfig)
	mux.HandleFunc("GET /auth/login", s.handleLogin)
	mux.HandleFunc("GET /auth/callback", s.handleCallback)
	mux.HandleFunc("POST /auth/logout", s.handleLogout)
	mux.HandleFunc("POST /auth/logout-all", s.handleLogoutAll)
	mux.HandleFunc("POST /auth/dev-login", s.handleDevLogin)
}

type ctxKey struct{}

// WithUser returns a context that carries the signed-in user.
func WithUser(ctx context.Context, u *store.User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// UserFromContext returns the signed-in user, or nil outside an authenticated request.
func UserFromContext(ctx context.Context) *store.User {
	u, _ := ctx.Value(ctxKey{}).(*store.User)
	return u
}

// RequireUser is the middleware for /api/v1: it resolves the session cookie, puts the user
// into the request's context, and answers 401 without a valid session.
func (s *Service) RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := s.userOfRequest(r)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				err = httpx.Unauthorized()
			}
			httpx.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), u)))
	})
}

// SessionAlive reports whether the request's session still exists. Long-running responses (the
// event stream) ask now and then, so they end when the user signs out or the session's time is up. A failing database does
// not count as signed out.
func (s *Service) SessionAlive(r *http.Request) bool {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return false
	}
	_, err = s.store.SessionUser(context.WithoutCancel(r.Context()), c.Value)
	return !errors.Is(err, store.ErrNotFound)
}

func (s *Service) userOfRequest(r *http.Request) (*store.User, error) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return nil, store.ErrNotFound
	}
	return s.store.SessionUser(r.Context(), c.Value)
}

// CSRF is the middleware for everything that changes state: such requests must come from our
// own origin, shown by `Sec-Fetch-Site: same-origin` or an `Origin` header that names this
// server. Otherwise 403. Safe methods pass.
func (s *Service) CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if !s.sameOrigin(r) {
				httpx.WriteError(w, r, httpx.Forbidden("cross-origin request refused"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "same-origin" {
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	if origin == s.cfg.BaseURL {
		return true
	}
	// Reached under another name than BEE_BASE_URL (an IP, a dev proxy that keeps the Host):
	// the page's origin must be the host the request was sent to. Behind https the page must be
	// https too: a page that an attacker in the network serves on http://<our host> is not us.
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.Host != r.Host {
		return false
	}
	return u.Scheme == "https" || !s.cfg.SecureCookies()
}

// localOrConfiguredHost reports whether the request was sent to this machine by a loopback name
// or to the host of BEE_BASE_URL. The dev login answers nobody else: a foreign web page that
// points its own name at this server (DNS rebinding) passes the Origin check, since origin and
// host match, and could otherwise sign itself in.
func (s *Service) localOrConfiguredHost(r *http.Request) bool {
	if base, err := url.Parse(s.cfg.BaseURL); err == nil && strings.EqualFold(r.Host, base.Host) {
		return true
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Service) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: token, Path: "/",
		MaxAge:   int(store.SessionLifetime / time.Second),
		HttpOnly: true, Secure: s.cfg.SecureCookies(), SameSite: http.SameSiteLaxMode,
	})
}

func (s *Service) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.cfg.SecureCookies(), SameSite: http.SameSiteLaxMode,
	})
}

// SignIn upserts the user for an identity, opens a session and sets the cookie.
func (s *Service) SignIn(w http.ResponseWriter, r *http.Request, id store.Identity) (*store.User, error) {
	u, err := s.store.UpsertUser(r.Context(), s.store.DB(), id)
	if err != nil {
		return nil, err
	}
	token, err := s.store.CreateSession(r.Context(), u.ID, store.SessionLifetime)
	if err != nil {
		return nil, err
	}
	s.setSessionCookie(w, token)
	return u, nil
}

func (s *Service) handleConfig(w http.ResponseWriter, r *http.Request) {
	demo, err := s.demoUsers(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		DevAuth   bool       `json:"dev_auth"`
		OIDC      bool       `json:"oidc"`
		DemoUsers []DemoUser `json:"demo_users,omitempty"`
		SourceURL string     `json:"source_url,omitempty"`
	}{s.cfg.DevAuth, s.cfg.OIDCEnabled(), demo, s.cfg.SourceURL})
}

// demoUsers returns those of DemoUsers who exist here, with the names they have now. Nobody where
// the dev login would not answer: the names are for those who could sign in as them.
func (s *Service) demoUsers(r *http.Request) ([]DemoUser, error) {
	if !s.cfg.DevAuth || !s.localOrConfiguredHost(r) {
		return nil, nil
	}
	var found []DemoUser
	for _, d := range DemoUsers {
		u, err := s.store.UserByIdentity(r.Context(), s.store.DB(), DevIssuer, d.Email)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		found = append(found, DemoUser{Name: u.Name, Email: d.Email})
	}
	return found, nil
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		if err := s.store.DeleteSession(r.Context(), c.Value); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	s.clearSessionCookie(w)
	httpx.NoContent(w)
}

// handleLogoutAll ends every session of the caller, the one of this request included. Without a
// valid session nobody knows whose sessions to end: 401, so that the client does not claim it did.
func (s *Service) handleLogoutAll(w http.ResponseWriter, r *http.Request) {
	u, err := s.userOfRequest(r)
	if errors.Is(err, store.ErrNotFound) {
		err = httpx.Unauthorized()
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	n, err := s.store.DeleteSessionsOfUser(r.Context(), u.ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.log.Info("signed out everywhere", "user", u.ID, "sessions", n)
	s.clearSessionCookie(w)
	httpx.NoContent(w)
}

func (s *Service) handleDevLogin(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.DevAuth {
		httpx.WriteError(w, r, httpx.NotFound("not found"))
		return
	}
	if !s.localOrConfiguredHost(r) {
		httpx.WriteError(w, r, httpx.Forbidden("the dev login only answers on localhost and on the host of BEE_BASE_URL"))
		return
	}
	var in struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Name = strings.TrimSpace(in.Name)
	if addr, err := mail.ParseAddress(in.Email); err != nil || addr.Address != in.Email {
		httpx.WriteError(w, r, httpx.Invalid("email", "must be an e-mail address"))
		return
	}
	if in.Name == "" { // whoever has been here keeps their name
		switch u, err := s.store.UserByIdentity(r.Context(), s.store.DB(), DevIssuer, in.Email); {
		case err == nil:
			in.Name = u.Name
		case errors.Is(err, store.ErrNotFound):
			in.Name = nameFromEmail(in.Email)
		default:
			httpx.WriteError(w, r, err)
			return
		}
	}
	if _, err := s.SignIn(w, r, store.Identity{Issuer: DevIssuer, Subject: in.Email, Name: in.Name, Email: in.Email}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func nameFromEmail(email string) string {
	local, _, _ := strings.Cut(email, "@")
	if local == "" {
		return "User"
	}
	return local
}

// safeReturnTo accepts only paths on this server as the place to go after signing in.
func safeReturnTo(raw string) string {
	if raw == "" || raw[0] != '/' || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\\\r\n\t") {
		return "/"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host != "" || u.Scheme != "" {
		return "/"
	}
	if strings.HasPrefix(u.Path, "/auth/") || strings.HasPrefix(u.Path, "/api/") {
		return "/"
	}
	return raw
}

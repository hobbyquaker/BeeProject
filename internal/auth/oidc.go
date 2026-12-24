package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/hobbyquaker/BeeProject/internal/store"
)

// flowCookie carries the state of one sign-in attempt from /auth/login to /auth/callback.
const flowCookie = "bee_oidc"

const flowTTL = 10 * time.Minute

type oidcClient struct {
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth    oauth2.Config
}

// HTTPClient is used for all requests to the identity provider.
var HTTPClient = &http.Client{Timeout: 15 * time.Second}

// discoveryRetryAfter is how long a failed discovery is remembered: while the identity provider is
// down, every visitor of /auth/login would otherwise wait for the timeout, one after the other.
var discoveryRetryAfter = 10 * time.Second // a variable for the tests

// client returns the OIDC client, running discovery on first use. A failed discovery is
// remembered only for a moment, so a sign-in soon after tries again.
func (s *Service) client() (*oidcClient, error) {
	s.oidcMu.Lock()
	defer s.oidcMu.Unlock()
	if s.oidc != nil {
		return s.oidc, nil
	}
	if s.oidcErr != nil && time.Since(s.oidcErrAt) < discoveryRetryAfter {
		return nil, s.oidcErr
	}
	// The provider keeps this context for fetching its keys later, so it must not be a
	// request's context.
	ctx := oidc.ClientContext(context.Background(), HTTPClient)
	provider, err := oidc.NewProvider(ctx, s.cfg.OIDCIssuer)
	if err != nil {
		s.oidcErr, s.oidcErrAt = fmt.Errorf("oidc discovery at %s: %w", s.cfg.OIDCIssuer, err), time.Now()
		return nil, s.oidcErr
	}
	s.oidc = &oidcClient{
		provider: provider,
		verifier: provider.Verifier(&oidc.Config{ClientID: s.cfg.OIDCClientID}),
		oauth: oauth2.Config{
			ClientID:     s.cfg.OIDCClientID,
			ClientSecret: s.cfg.OIDCClientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  s.cfg.BaseURL + "/auth/callback",
			Scopes:       s.cfg.OIDCScopes,
		},
	}
	return s.oidc, nil
}

type flowState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	ReturnTo string `json:"r"`
}

func randomString() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err) // the system's random source is broken
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// loginFailed sends the browser back to the login page, which shows a message for the code.
func (s *Service) loginFailed(w http.ResponseWriter, r *http.Request, code string, err error) {
	s.log.WarnContext(r.Context(), "sign-in failed", "reason", code, "err", err)
	http.Redirect(w, r, "/login?error="+url.QueryEscape(code), http.StatusSeeOther)
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.OIDCEnabled() {
		s.loginFailed(w, r, "oidc_disabled", nil)
		return
	}
	c, err := s.client()
	if err != nil {
		s.loginFailed(w, r, "oidc_unavailable", err)
		return
	}
	flow := flowState{
		State: randomString(), Nonce: randomString(), Verifier: oauth2.GenerateVerifier(),
		ReturnTo: safeReturnTo(r.URL.Query().Get("return_to")),
	}
	raw, _ := json.Marshal(flow)
	http.SetCookie(w, &http.Cookie{
		Name: flowCookie, Value: base64.RawURLEncoding.EncodeToString(raw), Path: "/auth",
		MaxAge: int(flowTTL / time.Second), HttpOnly: true, Secure: s.cfg.SecureCookies(), SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, c.oauth.AuthCodeURL(flow.State, oidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier)), http.StatusFound)
}

func (s *Service) handleCallback(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.OIDCEnabled() {
		s.loginFailed(w, r, "oidc_disabled", nil)
		return
	}
	var flow flowState
	fc, err := r.Cookie(flowCookie)
	if err == nil {
		var raw []byte
		if raw, err = base64.RawURLEncoding.DecodeString(fc.Value); err == nil {
			err = json.Unmarshal(raw, &flow)
		}
	}
	// One attempt per cookie.
	http.SetCookie(w, &http.Cookie{Name: flowCookie, Value: "", Path: "/auth", MaxAge: -1,
		HttpOnly: true, Secure: s.cfg.SecureCookies(), SameSite: http.SameSiteLaxMode})
	q := r.URL.Query()
	if err != nil || flow.State == "" ||
		subtle.ConstantTimeCompare([]byte(flow.State), []byte(q.Get("state"))) != 1 {
		s.loginFailed(w, r, "oidc_state", err)
		return
	}
	if idpErr := q.Get("error"); idpErr != "" {
		s.loginFailed(w, r, "oidc_denied", fmt.Errorf("%s: %s", idpErr, q.Get("error_description")))
		return
	}
	c, err := s.client()
	if err != nil {
		s.loginFailed(w, r, "oidc_unavailable", err)
		return
	}
	id, err := s.exchange(r.Context(), c, q.Get("code"), flow)
	if err != nil {
		code := "oidc_failed"
		if errors.Is(err, errSharedSecretSignature) {
			// Its own code, because the cause is a setting at the provider and the page can say which.
			code = "oidc_signing_key"
		}
		s.loginFailed(w, r, code, err)
		return
	}
	u, err := s.SignIn(w, r, *id)
	if err != nil {
		s.loginFailed(w, r, "internal", err)
		return
	}
	s.log.InfoContext(r.Context(), "signed in", "user_id", u.ID, "email", u.Email)
	http.Redirect(w, r, safeReturnTo(flow.ReturnTo), http.StatusSeeOther)
}

// errSharedSecretSignature: the provider signed the ID token with the client secret (HS256 and
// its relatives) instead of a key. Such tokens stay refused: everybody who knows the secret could
// make one. It happens when the provider has no signing key selected (Authentik: the provider's
// "Signing Key" is empty), a mistake that is easy to make at the first set-up.
var errSharedSecretSignature = errors.New("the identity provider signs with a shared secret, select a signing key on the provider")

// tokenAlg reads the "alg" of a JWT's header without verifying anything; empty if it has none.
func tokenAlg(jwt string) string {
	head, _, _ := strings.Cut(jwt, ".")
	raw, err := base64.RawURLEncoding.DecodeString(head)
	if err != nil {
		return ""
	}
	var h struct {
		Alg string `json:"alg"`
	}
	json.Unmarshal(raw, &h) //nolint:errcheck // empty is the answer then
	return h.Alg
}

// exchange trades the code for tokens, verifies the ID token and reads the identity from it.
func (s *Service) exchange(ctx context.Context, c *oidcClient, code string, flow flowState) (*store.Identity, error) {
	if code == "" {
		return nil, errors.New("no code in the callback")
	}
	ctx = oidc.ClientContext(ctx, HTTPClient)
	token, err := c.oauth.Exchange(ctx, code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		return nil, fmt.Errorf("code exchange: %w", err)
	}
	rawID, _ := token.Extra("id_token").(string)
	if rawID == "" {
		return nil, errors.New("the token response has no id_token")
	}
	idToken, err := c.verifier.Verify(ctx, rawID)
	if err != nil {
		if alg := tokenAlg(rawID); strings.HasPrefix(alg, "HS") {
			return nil, fmt.Errorf("id token: %w (%s): %w", errSharedSecretSignature, alg, err)
		}
		return nil, fmt.Errorf("id token: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(flow.Nonce)) != 1 {
		return nil, errors.New("id token: nonce mismatch")
	}
	var claims struct {
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
		Nickname          string `json:"nickname"`
		Email             string `json:"email"`
		Picture           string `json:"picture"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return nil, fmt.Errorf("id token claims: %w", err)
	}
	if claims.Name == "" && claims.Email == "" && claims.PreferredUsername == "" {
		// Some providers keep the profile out of the ID token; ask the userinfo endpoint.
		if info, err := c.provider.UserInfo(ctx, oauth2.StaticTokenSource(token)); err == nil && info.Subject == idToken.Subject {
			info.Claims(&claims) //nolint:errcheck // best effort
		}
	}
	name := claims.Name
	for _, alt := range []string{claims.PreferredUsername, claims.Nickname, nameFromEmail(claims.Email)} {
		if name == "" {
			name = alt
		}
	}
	// Only http(s) pictures: the URL ends up in an <img src>.
	if u, err := url.Parse(claims.Picture); err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		claims.Picture = ""
	}
	return &store.Identity{Issuer: idToken.Issuer, Subject: idToken.Subject, Name: name, Email: claims.Email, AvatarURL: claims.Picture}, nil
}

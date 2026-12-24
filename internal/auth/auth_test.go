package auth

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/config"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/events"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// fakeIssuer is a minimal OpenID provider: discovery, keys, an authorize endpoint that
// approves at once, and a token endpoint that checks PKCE and the client's secret.
type fakeIssuer struct {
	t   *testing.T
	srv *httptest.Server
	key *rsa.PrivateKey

	mu        sync.Mutex
	challenge string // code_challenge of the pending authorization
	nonce     string
	// Knobs for the unhappy paths.
	claims      map[string]any // merged over the default claims
	signWith    *rsa.PrivateKey
	hs256       bool // sign with the client secret, as a provider without a signing key does
	forceNonce  string
	deny        bool
	wrongState  bool
	tokenCalls  int
	lastAuthURL *url.URL
}

var testKey = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func newFakeIssuer(t *testing.T) *fakeIssuer {
	f := &fakeIssuer{t: t, key: testKey()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"issuer": f.srv.URL, "authorization_endpoint": f.srv.URL + "/authorize", "token_endpoint": f.srv.URL + "/token",
			"jwks_uri": f.srv.URL + "/keys", "userinfo_endpoint": f.srv.URL + "/userinfo",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, r *http.Request) {
		pub := f.key.PublicKey
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
			"n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f.mu.Lock()
		f.lastAuthURL = r.URL
		f.challenge, f.nonce = q.Get("code_challenge"), q.Get("nonce")
		deny, wrongState := f.deny, f.wrongState
		f.mu.Unlock()
		back, _ := url.Parse(q.Get("redirect_uri"))
		v := url.Values{"state": {q.Get("state")}}
		if wrongState {
			v.Set("state", "forged")
		}
		if deny {
			v.Set("error", "access_denied")
		} else {
			v.Set("code", "the-code")
		}
		back.RawQuery = v.Encode()
		http.Redirect(w, r, back.String(), http.StatusFound)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.tokenCalls++
		r.ParseForm()
		id, secret, _ := r.BasicAuth()
		if id == "" {
			id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
		}
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if id != "bee" || secret != "s3cret" || r.PostForm.Get("code") != "the-code" || f.challenge == "" || b64(sum[:]) != f.challenge {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		nonce := f.nonce
		if f.forceNonce != "" {
			nonce = f.forceNonce
		}
		claims := map[string]any{
			"iss": f.srv.URL, "aud": "bee", "sub": "user-123", "nonce": nonce,
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
			"name": "Ada Lovelace", "email": "ada@example.test", "picture": "https://img.example/ada.png",
		}
		for k, v := range f.claims {
			if v == nil {
				delete(claims, k)
			} else {
				claims[k] = v
			}
		}
		key := f.key
		if f.signWith != nil {
			key = f.signWith
		}
		token := signJWT(key, claims)
		if f.hs256 {
			head, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
			body, _ := json.Marshal(claims)
			mac := hmac.New(sha256.New, []byte("s3cret"))
			mac.Write([]byte(b64(head) + "." + b64(body)))
			token = b64(head) + "." + b64(body) + "." + b64(mac.Sum(nil))
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": token})
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"sub": "user-123", "preferred_username": "ada", "email": "ada@userinfo.test"})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func signJWT(key *rsa.PrivateKey, claims map[string]any) string {
	head, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "k1"})
	body, _ := json.Marshal(claims)
	signed := b64(head) + "." + b64(body)
	sum := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return signed + "." + b64(sig)
}

type testApp struct {
	t     *testing.T
	srv   *httptest.Server
	store *store.Store
	cfg   *config.Config
}

// newTestApp serves the auth routes, a protected GET/POST /api/v1/me behind the middleware
// chain, and a catch-all that plays the SPA.
func newTestApp(t *testing.T, issuer string, devAuth bool) *testApp {
	t.Helper()
	a := &testApp{t: t, store: store.New(dbtest.Open(t), events.NewHub())}
	mux := http.NewServeMux()
	a.srv = httptest.NewServer(mux)
	t.Cleanup(a.srv.Close)
	a.cfg = &config.Config{BaseURL: a.srv.URL, DevAuth: devAuth, OIDCScopes: []string{"openid", "profile", "email"}}
	if issuer != "" {
		a.cfg.OIDCIssuer, a.cfg.OIDCClientID, a.cfg.OIDCClientSecret = issuer, "bee", "s3cret"
	}
	svc := New(a.cfg, a.store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	authMux := http.NewServeMux()
	svc.Register(authMux)
	mux.Handle("/auth/", svc.CSRF(authMux))
	mux.Handle("/api/v1/me", svc.CSRF(svc.RequireUser(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(UserFromContext(r.Context()))
	}))))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "spa "+r.URL.RequestURI()) })
	return a
}

func (a *testApp) browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func get(t *testing.T, c *http.Client, url string) (*http.Response, string) {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

func (a *testApp) me(t *testing.T, c *http.Client) (int, store.User) {
	t.Helper()
	resp, body := get(t, c, a.srv.URL+"/api/v1/me")
	var u store.User
	json.Unmarshal([]byte(body), &u)
	return resp.StatusCode, u
}

func TestOIDCFlow(t *testing.T) {
	idp := newFakeIssuer(t)
	app := newTestApp(t, idp.srv.URL, false)
	browser := app.browser()

	if code, _ := app.me(t, browser); code != 401 {
		t.Fatalf("before signing in: %d", code)
	}
	resp, body := get(t, browser, app.srv.URL+"/auth/login?return_to=/p/BEE/board%3Ftask%3DBEE-1")
	if resp.StatusCode != 200 || body != "spa /p/BEE/board?task=BEE-1" {
		t.Fatalf("after the flow: %d %q (at %s)", resp.StatusCode, body, resp.Request.URL)
	}
	// The authorization request carried PKCE, state, nonce and the scopes.
	q := idp.lastAuthURL.Query()
	if q.Get("code_challenge_method") != "S256" || len(q.Get("code_challenge")) < 40 || q.Get("state") == "" || q.Get("nonce") == "" ||
		q.Get("scope") != "openid profile email" || q.Get("redirect_uri") != app.srv.URL+"/auth/callback" || q.Get("response_type") != "code" {
		t.Errorf("authorization request: %v", q)
	}
	code, u := app.me(t, browser)
	if code != 200 || u.Name != "Ada Lovelace" || u.Email != "ada@example.test" || u.AvatarURL == nil || *u.AvatarURL != "https://img.example/ada.png" {
		t.Fatalf("me: %d %+v", code, u)
	}
	// The session cookie is HttpOnly and Lax; the flow cookie is gone.
	base, _ := url.Parse(app.srv.URL + "/auth/callback")
	for _, c := range browser.Jar.Cookies(base) {
		if c.Name == flowCookie {
			t.Error("the flow cookie survived the callback")
		}
	}
	var issuer string
	app.store.DB().QueryRow(`SELECT issuer FROM users WHERE subject = 'user-123'`).Scan(&issuer)
	if issuer != idp.srv.URL {
		t.Errorf("issuer = %q", issuer)
	}

	// A second login of the same subject updates the same user (new name, no picture).
	idp.claims = map[string]any{"name": "Ada King", "picture": "javascript:alert(1)"}
	second := app.browser()
	get(t, second, app.srv.URL+"/auth/login")
	_, u2 := app.me(t, second)
	if u2.ID != u.ID || u2.Name != "Ada King" || u2.AvatarURL != nil {
		t.Errorf("second login: %+v", u2)
	}
	if n := dbtest.Count(t, app.store.DB(), `SELECT count(*) FROM users`); n != 1 {
		t.Errorf("users = %d", n)
	}

	// No profile in the ID token: the userinfo endpoint fills in.
	idp.claims = map[string]any{"name": nil, "email": nil, "picture": nil}
	third := app.browser()
	get(t, third, app.srv.URL+"/auth/login")
	if _, u3 := app.me(t, third); u3.Name != "ada" || u3.Email != "ada@userinfo.test" {
		t.Errorf("userinfo fallback: %+v", u3)
	}
	idp.claims = nil

	// Logout ends the session on the server.
	req, _ := http.NewRequest("POST", app.srv.URL+"/auth/logout", nil)
	req.Header.Set("Origin", app.srv.URL)
	resp, err := browser.Do(req)
	if err != nil || resp.StatusCode != 204 {
		t.Fatalf("logout: %v %v", resp, err)
	}
	if code, _ := app.me(t, browser); code != 401 {
		t.Errorf("after logout: %d", code)
	}
	if n := dbtest.Count(t, app.store.DB(), `SELECT count(*) FROM sessions`); n != 2 {
		t.Errorf("sessions = %d, want the two other browsers'", n)
	}
}

// Thirty days after the sign-in the session is over, used or not, and the way back is the identity
// provider. The clock is injected.
func TestSessionEndsAfterThirtyDays(t *testing.T) {
	idp := newFakeIssuer(t)
	app := newTestApp(t, idp.srv.URL, false)
	start := time.Now()
	now := start
	app.store.SetSessionClock(func() time.Time { return now })
	svc := New(app.cfg, app.store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	browser := app.browser()
	get(t, browser, app.srv.URL+"/auth/login")
	base, _ := url.Parse(app.srv.URL + "/")
	stream := httptest.NewRequest("GET", "/api/v1/events", nil)
	for _, c := range browser.Jar.Cookies(base) {
		stream.AddCookie(c)
	}

	for day := range 30 {
		now = start.Add(time.Duration(day) * 24 * time.Hour)
		resp, _ := get(t, browser, app.srv.URL+"/api/v1/me")
		if resp.StatusCode != 200 {
			t.Fatalf("day %d: %d", day, resp.StatusCode)
		}
		if c := resp.Header.Get("Set-Cookie"); c != "" {
			t.Fatalf("day %d: the cookie is renewed: %s", day, c)
		}
	}
	if !svc.SessionAlive(stream) {
		t.Error("the event stream's session is over too early")
	}
	now = start.Add(30*24*time.Hour + time.Second)
	if code, _ := app.me(t, browser); code != 401 {
		t.Errorf("after 30 days of daily use: %d, want 401", code)
	}
	if svc.SessionAlive(stream) {
		t.Error("the event stream outlives the session")
	}
	if resp, body := get(t, browser, app.srv.URL+"/auth/login?return_to=/p/BEE/board%3Ftask%3DBEE-1"); body != "spa /p/BEE/board?task=BEE-1" {
		t.Errorf("signing in again: %d %q", resp.StatusCode, body)
	}
	if code, _ := app.me(t, browser); code != 200 {
		t.Errorf("after signing in again: %d", code)
	}
}

func TestLogoutAll(t *testing.T) {
	app := newTestApp(t, "", true)
	post := func(c *http.Client, path, body, origin string) int {
		t.Helper()
		req, _ := http.NewRequest("POST", app.srv.URL+path, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	laptop, phone, other := app.browser(), app.browser(), app.browser()
	for _, c := range []*http.Client{laptop, phone} {
		if code := post(c, "/auth/dev-login", `{"email":"olga@example.test"}`, app.srv.URL); code != 204 {
			t.Fatalf("sign in: %d", code)
		}
	}
	post(other, "/auth/dev-login", `{"email":"jonas@example.test"}`, app.srv.URL)

	if code := post(app.browser(), "/auth/logout-all", "", app.srv.URL); code != 401 {
		t.Errorf("without a session: %d, want 401", code)
	}
	if code := post(laptop, "/auth/logout-all", "", "https://evil.example"); code != 403 {
		t.Errorf("from another site: %d, want 403", code)
	}
	if code, _ := app.me(t, phone); code != 200 {
		t.Fatalf("the refused attempts ended a session: %d", code)
	}
	if code := post(laptop, "/auth/logout-all", "", app.srv.URL); code != 204 {
		t.Fatalf("logout-all: %d", code)
	}
	base, _ := url.Parse(app.srv.URL + "/")
	if left := laptop.Jar.Cookies(base); len(left) != 0 {
		t.Errorf("the cookie stays: %v", left)
	}
	for name, c := range map[string]*http.Client{"laptop": laptop, "phone": phone} {
		if code, _ := app.me(t, c); code != 401 {
			t.Errorf("%s after logout-all: %d, want 401", name, code)
		}
	}
	if code, _ := app.me(t, other); code != 200 {
		t.Errorf("somebody else was signed out: %d", code)
	}
}

func TestOIDCRefusals(t *testing.T) {
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	tests := []struct {
		name      string
		setup     func(f *fakeIssuer)
		wantError string
	}{
		{"wrong nonce", func(f *fakeIssuer) { f.forceNonce = "replayed" }, "oidc_failed"},
		{"signed by another key", func(f *fakeIssuer) { f.signWith = other }, "oidc_failed"},
		{"for another client", func(f *fakeIssuer) { f.claims = map[string]any{"aud": "someone-else"} }, "oidc_failed"},
		{"from another issuer", func(f *fakeIssuer) { f.claims = map[string]any{"iss": "https://evil.example"} }, "oidc_failed"},
		{"expired", func(f *fakeIssuer) { f.claims = map[string]any{"exp": time.Now().Add(-time.Hour).Unix()} }, "oidc_failed"},
		{"denied at the provider", func(f *fakeIssuer) { f.deny = true }, "oidc_denied"},
		{"signed with the client secret (no signing key at the provider)", func(f *fakeIssuer) { f.hs256 = true }, "oidc_signing_key"},
		{"forged state", func(f *fakeIssuer) { f.wrongState = true }, "oidc_state"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			idp := newFakeIssuer(t)
			tt.setup(idp)
			app := newTestApp(t, idp.srv.URL, false)
			browser := app.browser()
			resp, _ := get(t, browser, app.srv.URL+"/auth/login")
			if got := resp.Request.URL.Path + "?" + resp.Request.URL.RawQuery; got != "/login?error="+tt.wantError {
				t.Errorf("landed on %s", got)
			}
			if code, _ := app.me(t, browser); code != 401 {
				t.Errorf("signed in anyway: %d", code)
			}
			if n := dbtest.Count(t, app.store.DB(), `SELECT (SELECT count(*) FROM users) + (SELECT count(*) FROM sessions)`); n != 0 {
				t.Errorf("%d rows were written", n)
			}
		})
	}

	t.Run("callback without a login", func(t *testing.T) {
		idp := newFakeIssuer(t)
		app := newTestApp(t, idp.srv.URL, false)
		resp, _ := get(t, app.browser(), app.srv.URL+"/auth/callback?code=the-code&state=x")
		if resp.Request.URL.RawQuery != "error=oidc_state" || idp.tokenCalls != 0 {
			t.Errorf("landed on %s, token calls %d", resp.Request.URL, idp.tokenCalls)
		}
	})
	t.Run("a stolen code without the verifier", func(t *testing.T) {
		// The attacker starts an own flow (own cookie, own verifier) and replays the victim's code:
		// the provider refuses because the verifier does not match the victim's challenge.
		idp := newFakeIssuer(t)
		app := newTestApp(t, idp.srv.URL, false)
		noRedirect := app.browser()
		noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		resp, _ := get(t, noRedirect, app.srv.URL+"/auth/login") // attacker's flow: sets the cookie
		state := mustParse(resp.Header.Get("Location")).Query().Get("state")
		idp.mu.Lock()
		idp.challenge = "challenge-of-the-victim"
		idp.mu.Unlock()
		resp, _ = get(t, noRedirect, app.srv.URL+"/auth/callback?code=the-code&state="+state)
		if loc := resp.Header.Get("Location"); loc != "/login?error=oidc_failed" {
			t.Errorf("redirected to %s", loc)
		}
	})
	t.Run("issuer down, then up", func(t *testing.T) {
		idp := newFakeIssuer(t)
		down := httptest.NewServer(http.NotFoundHandler())
		app := newTestApp(t, down.URL, false)
		down.Close()
		resp, _ := get(t, app.browser(), app.srv.URL+"/auth/login")
		if resp.Request.URL.RawQuery != "error=oidc_unavailable" {
			t.Errorf("landed on %s", resp.Request.URL)
		}
		app.cfg.OIDCIssuer = idp.srv.URL // "comes back"
		// The failure is remembered for a moment, so the waiting visitors do not queue up for the timeout …
		if resp, _ := get(t, app.browser(), app.srv.URL+"/auth/login"); resp.Request.URL.RawQuery != "error=oidc_unavailable" {
			t.Errorf("right after the failure: landed on %s", resp.Request.URL)
		}
		// … and discovery is tried again after that.
		defer func(d time.Duration) { discoveryRetryAfter = d }(discoveryRetryAfter)
		discoveryRetryAfter = 0
		browser := app.browser()
		get(t, browser, app.srv.URL+"/auth/login")
		if code, _ := app.me(t, browser); code != 200 {
			t.Errorf("after the issuer came back: %d", code)
		}
	})
	t.Run("oidc not configured", func(t *testing.T) {
		app := newTestApp(t, "", true)
		for _, path := range []string{"/auth/login", "/auth/callback?code=x&state=y"} {
			resp, _ := get(t, app.browser(), app.srv.URL+path)
			if resp.Request.URL.RawQuery != "error=oidc_disabled" {
				t.Errorf("%s landed on %s", path, resp.Request.URL)
			}
		}
	})
}

func mustParse(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return u
}

func TestReturnTo(t *testing.T) {
	for in, want := range map[string]string{
		"":                      "/",
		"/":                     "/",
		"/p/BEE/board?task=B-1": "/p/BEE/board?task=B-1",
		"https://evil.example":  "/",
		"//evil.example":        "/",
		"/\\evil.example":       "/",
		"/ok\r\nSet-Cookie: x":  "/",
		"p/BEE":                 "/",
		"javascript:alert(1)":   "/",
		"/auth/login":           "/",
		"/api/v1/me":            "/",
		"/login":                "/login",
	} {
		if got := safeReturnTo(in); got != want {
			t.Errorf("safeReturnTo(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDevLoginAndConfig(t *testing.T) {
	post := func(app *testApp, c *http.Client, path, body string, headers map[string]string) *http.Response {
		req, _ := http.NewRequest("POST", app.srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}

	app := newTestApp(t, "", true)
	origin := map[string]string{"Origin": app.srv.URL}
	if _, body := get(t, app.browser(), app.srv.URL+"/auth/config"); strings.TrimSpace(body) != `{"dev_auth":true,"oidc":false}` {
		t.Errorf("config: %s", body)
	}
	browser := app.browser()
	if resp := post(app, browser, "/auth/dev-login", `{"email":" Grace@Example.test ","name":""}`, origin); resp.StatusCode != 204 {
		t.Fatalf("dev login: %d", resp.StatusCode)
	}
	var session *http.Cookie
	for _, c := range browser.Jar.Cookies(mustParse(app.srv.URL)) {
		if c.Name == SessionCookie {
			session = c
		}
	}
	if session == nil {
		t.Fatal("no session cookie")
	}
	code, u := app.me(t, browser)
	if code != 200 || u.Email != "grace@example.test" || u.Name != "grace" {
		t.Errorf("me: %d %+v", code, u)
	}
	// Same e-mail again: the same user, the given name.
	other := app.browser()
	post(app, other, "/auth/dev-login", `{"email":"grace@example.test","name":"Grace Hopper"}`, origin)
	if _, u2 := app.me(t, other); u2.ID != u.ID || u2.Name != "Grace Hopper" {
		t.Errorf("second dev login: %+v", u2)
	}
	// Without a name the user keeps the one they have.
	again := app.browser()
	post(app, again, "/auth/dev-login", `{"email":"grace@example.test"}`, origin)
	if _, u3 := app.me(t, again); u3.ID != u.ID || u3.Name != "Grace Hopper" {
		t.Errorf("dev login without a name: %+v", u3)
	}

	// The people of the demo data are offered once they exist, under the name they have.
	post(app, app.browser(), "/auth/dev-login", `{"email":"pia@example.org","name":"Pia S."}`, origin)
	post(app, app.browser(), "/auth/dev-login", `{"email":"olga@example.org","name":"Olga Meier"}`, origin)
	if _, body := get(t, app.browser(), app.srv.URL+"/auth/config"); strings.TrimSpace(body) !=
		`{"dev_auth":true,"oidc":false,"demo_users":[{"name":"Olga Meier","email":"olga@example.org"},{"name":"Pia S.","email":"pia@example.org"}]}` {
		t.Errorf("config with demo users: %s", body)
	}
	for _, body := range []string{`{"email":"not-an-address"}`, `{"email":""}`, `{"email":"Grace <g@example.test>"}`} {
		if resp := post(app, app.browser(), "/auth/dev-login", body, origin); resp.StatusCode != 422 {
			t.Errorf("%s: %d", body, resp.StatusCode)
		}
	}
	if resp := post(app, app.browser(), "/auth/dev-login", `{`, origin); resp.StatusCode != 400 {
		t.Errorf("broken body: %d", resp.StatusCode)
	}

	// CSRF: mutating requests need proof of the same origin.
	csrf := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"no origin at all", nil, 403},
		{"foreign origin", map[string]string{"Origin": "https://evil.example"}, 403},
		{"null origin", map[string]string{"Origin": "null"}, 403},
		{"cross-site fetch", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, 403},
		{"same-site is not same-origin", map[string]string{"Sec-Fetch-Site": "same-site"}, 403},
		{"base url origin", origin, 200},
		{"sec-fetch-site same-origin", map[string]string{"Sec-Fetch-Site": "same-origin"}, 200},
		{"origin equal to the host reached", map[string]string{"Origin": "http://" + mustParse(app.srv.URL).Host}, 200},
	}
	for _, tt := range csrf {
		if resp := post(app, browser, "/api/v1/me", `{}`, tt.headers); resp.StatusCode != tt.want {
			t.Errorf("csrf, %s: %d, want %d", tt.name, resp.StatusCode, tt.want)
		}
	}
	if resp := post(app, browser, "/auth/logout", ``, nil); resp.StatusCode != 403 {
		t.Errorf("logout without origin: %d", resp.StatusCode)
	}

	// An unknown or expired cookie is a 401, in the contract's envelope.
	req, _ := http.NewRequest("GET", app.srv.URL+"/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "made-up"})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 401 || strings.TrimSpace(string(body)) != `{"error":{"code":"unauthorized","message":"sign in to continue"}}` {
		t.Errorf("made-up cookie: %d %s", resp.StatusCode, body)
	}

	// The cookie lives as long as the session and is not for scripts or other sites.
	resp = post(app, app.browser(), "/auth/dev-login", `{"email":"dev@example.test"}`, map[string]string{"Origin": app.srv.URL})
	if sc := resp.Header.Get("Set-Cookie"); !strings.Contains(sc, SessionCookie+"=") || !strings.Contains(sc, "HttpOnly") || !strings.Contains(sc, "SameSite=Lax") || !strings.Contains(sc, "Max-Age=2592000") {
		t.Errorf("session cookie: %q", sc)
	}

	// Without BEE_DEV_AUTH the endpoint does not exist.
	idp := newFakeIssuer(t)
	prod := newTestApp(t, idp.srv.URL, false)
	if _, err := prod.store.UpsertUser(context.Background(), prod.store.DB(), store.Identity{Issuer: DevIssuer, Subject: "olga@example.org", Name: "Olga"}); err != nil {
		t.Fatal(err)
	}
	if resp := post(prod, prod.browser(), "/auth/dev-login", `{"email":"x@example.test"}`, map[string]string{"Origin": prod.srv.URL}); resp.StatusCode != 404 {
		t.Errorf("dev login in production: %d", resp.StatusCode)
	}
	if _, body := get(t, prod.browser(), prod.srv.URL+"/auth/config"); strings.TrimSpace(body) != `{"dev_auth":false,"oidc":true}` {
		t.Errorf("config: %s", body)
	}
}

func TestSecureCookie(t *testing.T) {
	app := newTestApp(t, "", true)
	app.cfg.BaseURL = "https://bee.example"
	req, _ := http.NewRequest("POST", app.srv.URL+"/auth/dev-login", strings.NewReader(`{"email":"a@example.test"}`))
	req.Header.Set("Origin", "https://bee.example")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if sc := resp.Header.Get("Set-Cookie"); resp.StatusCode != 204 || !strings.Contains(sc, "; Secure") {
		t.Errorf("%d, cookie %q", resp.StatusCode, sc)
	}
}

// What the security pass of item 16 added.
func TestHardening(t *testing.T) {
	post := func(app *testApp, path, host string, headers map[string]string) int {
		req, _ := http.NewRequest("POST", app.srv.URL+path, strings.NewReader(`{"email":"a@example.test"}`))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			if v == "" {
				req.Header.Del(k)
			} else {
				req.Header.Set(k, v)
			}
		}
		if host != "" {
			req.Host = host
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	t.Run("the dev login answers only on localhost and the configured host", func(t *testing.T) {
		app := newTestApp(t, "", true)
		// DNS rebinding: the attacker's name points at us, so origin and host match.
		if code := post(app, "/auth/dev-login", "evil.example:8080", map[string]string{"Origin": "http://evil.example:8080"}); code != 403 {
			t.Errorf("rebound host: %d, want 403", code)
		}
		for _, host := range []string{"localhost:5173", "127.0.0.1:9", "[::1]:8080", ""} {
			origin := "http://" + host
			if host == "" {
				origin = app.srv.URL
			}
			if code := post(app, "/auth/dev-login", host, map[string]string{"Origin": origin}); code != 204 {
				t.Errorf("host %q: %d, want 204", host, code)
			}
		}
		app.cfg.BaseURL = "http://bee.home.arpa:8080"
		if code := post(app, "/auth/dev-login", "bee.home.arpa:8080", map[string]string{"Origin": "http://bee.home.arpa:8080"}); code != 204 {
			t.Errorf("configured host: %d, want 204", code)
		}
	})

	t.Run("behind https a page on http is another origin", func(t *testing.T) {
		app := newTestApp(t, "", true)
		host := mustParse(app.srv.URL).Host
		if code := post(app, "/auth/dev-login", "", map[string]string{"Origin": "http://" + host}); code != 204 {
			t.Fatalf("http instance, http origin: %d", code)
		}
		app.cfg.BaseURL = "https://bee.example"
		if code := post(app, "/auth/dev-login", "", map[string]string{"Origin": "http://" + host}); code != 403 {
			t.Errorf("https instance, http origin of the same host: %d, want 403", code)
		}
		if code := post(app, "/auth/dev-login", "", map[string]string{"Origin": "https://" + host}); code != 204 {
			t.Errorf("https instance, https origin of the host reached: %d, want 204", code)
		}
	})

	t.Run("a body needs the JSON content type", func(t *testing.T) {
		app := newTestApp(t, "", true)
		for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
			if code := post(app, "/auth/dev-login", "", map[string]string{"Origin": app.srv.URL, "Content-Type": ct}); code != 415 {
				t.Errorf("content type %q: %d, want 415", ct, code)
			}
		}
	})

	t.Run("dev sessions end when the dev login is off", func(t *testing.T) {
		app := newTestApp(t, "", true)
		ctx := context.Background()
		dev, err := app.store.UpsertUser(ctx, app.store.DB(), store.Identity{Issuer: DevIssuer, Subject: "d", Name: "Dev", Email: "d@example.test"})
		if err != nil {
			t.Fatal(err)
		}
		real, err := app.store.UpsertUser(ctx, app.store.DB(), store.Identity{Issuer: "https://idp.example", Subject: "r", Name: "Real", Email: "r@example.test"})
		if err != nil {
			t.Fatal(err)
		}
		devToken, _ := app.store.CreateSession(ctx, dev.ID, time.Hour)
		realToken, _ := app.store.CreateSession(ctx, real.ID, time.Hour)
		log := slog.New(slog.NewTextHandler(io.Discard, nil))
		// With the dev login on, nothing happens.
		if err := New(app.cfg, app.store, log).EndDevSessions(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := app.store.SessionUser(ctx, devToken); err != nil {
			t.Fatalf("dev session with dev auth on: %v", err)
		}
		off := *app.cfg
		off.DevAuth = false
		if err := New(&off, app.store, log).EndDevSessions(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := app.store.SessionUser(ctx, devToken); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("dev session after the dev login was turned off: %v", err)
		}
		if _, err := app.store.SessionUser(ctx, realToken); err != nil {
			t.Errorf("the session of an OIDC user: %v", err)
		}
	})
}

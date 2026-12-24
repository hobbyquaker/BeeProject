package api

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/auth"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

func ctx() context.Context { return context.Background() }

func TestMeAndUsers(t *testing.T) {
	env := newTestEnv(t)
	olga, max := env.user("Olga"), env.user("Max")

	var me store.User
	olga.get("/me").ok(t, 200, &me)
	if me.ID != olga.ID || me.Name != "Olga" || me.Email != "olga@example.test" || me.AvatarURL != nil {
		t.Errorf("me: %+v", me)
	}
	if body := strings.TrimSpace(olga.get("/me").Body.String()); body != `{"id":1,"name":"Olga","email":"olga@example.test","avatar_url":null,"admin":false}` {
		t.Errorf("me json: %s", body)
	}
	var users []store.User
	max.get("/users").ok(t, 200, &users)
	if len(users) != 2 || users[0].Name != "Max" || users[1].Name != "Olga" {
		t.Errorf("users: %+v", users)
	}

	// Everything under /api/v1 needs a session, known route or not.
	anon := env.anonymous()
	for _, path := range []string{"/me", "/users", "/events", "/projects", "/nope"} {
		anon.get(path).fail(t, 401, "unauthorized")
	}
	anon.post("/projects", `{}`).fail(t, 401, "unauthorized")
	(&testClient{env: env, token: "made-up"}).get("/me").fail(t, 401, "unauthorized")

	// Unknown routes and wrong methods answer in the error envelope.
	olga.get("/nope").fail(t, 404, "not_found")
	olga.get("/api/v2/me").fail(t, 404, "not_found")
	resp := olga.delete("/me")
	resp.fail(t, 405, "bad_request")
	if allow := resp.Header().Get("Allow"); !strings.Contains(allow, "GET") {
		t.Errorf("Allow = %q", allow)
	}
	olga.get("/auth/nope").fail(t, 404, "not_found")

	// CSRF on the API.
	olga.request("POST", "/me", `{}`, map[string]string{"Origin": "https://evil.example"}).fail(t, 403, "forbidden")
	olga.request("POST", "/me", `{}`, map[string]string{"Origin": ""}).fail(t, 403, "forbidden")

	// Security headers on everything.
	if h := olga.get("/me").Header(); h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" || h.Get("Cache-Control") != "no-store" {
		t.Errorf("headers: %v", h)
	}
}

func TestAuthRoutesThroughRouter(t *testing.T) {
	env := newTestEnv(t)
	anon := env.anonymous()
	if body := strings.TrimSpace(anon.get("/auth/config").ok(t, 200, nil).Body.String()); body != `{"dev_auth":true,"oidc":false}` {
		t.Errorf("config: %s", body)
	}
	env.cfg.SourceURL = "https://git.example/bee"
	if body := strings.TrimSpace(anon.get("/auth/config").ok(t, 200, nil).Body.String()); body != `{"dev_auth":true,"oidc":false,"source_url":"https://git.example/bee"}` {
		t.Errorf("config with a source address: %s", body)
	}
	resp := anon.post("/auth/dev-login", map[string]string{"email": "dev@example.test", "name": "Dev"}).ok(t, 204, nil)
	var token string
	for _, c := range resp.Result().Cookies() {
		if c.Name == auth.SessionCookie {
			token = c.Value
		}
	}
	dev := &testClient{env: env, token: token}
	var me store.User
	dev.get("/me").ok(t, 200, &me)
	if me.Name != "Dev" {
		t.Errorf("me: %+v", me)
	}
	anon.request("POST", "/auth/dev-login", `{"email":"x@example.test"}`, map[string]string{"Origin": ""}).fail(t, 403, "forbidden")
	dev.post("/auth/logout", nil).ok(t, 204, nil)
	dev.get("/me").fail(t, 401, "unauthorized")
	anon.get("//healthz").ok(t, 200, nil)
}

func TestRoleHelpers(t *testing.T) {
	env := newTestEnv(t)
	owner, member, viewer, stranger := env.user("Olga"), env.user("Max"), env.user("Vera"), env.user("Sam")
	p := dbtest.Project(t, env.db, "BEE", owner.ID)
	dbtest.Member(t, env.db, p.ID, member.ID, "member")
	dbtest.Member(t, env.db, p.ID, viewer.ID, "viewer")
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})

	// Probe routes as a feature would write them.
	mux := http.NewServeMux()
	for min, name := range map[store.Role]string{store.RoleViewer: "read", store.RoleMember: "write", store.RoleOwner: "admin"} {
		env.api.route(mux, "GET /projects/{id}/"+name, func(w http.ResponseWriter, r *http.Request) error {
			id, role, err := env.api.pathProject(r, min)
			if err != nil {
				return err
			}
			httpx.WriteJSON(w, 200, map[string]any{"project_id": id, "role": role})
			return nil
		})
		env.api.route(mux, "GET /tasks/{id}/"+name, func(w http.ResponseWriter, r *http.Request) error {
			taskID, projectID, role, err := env.api.pathTask(r, min)
			if err != nil {
				return err
			}
			httpx.WriteJSON(w, 200, map[string]any{"task_id": taskID, "project_id": projectID, "role": role})
			return nil
		})
	}
	env.api.route(mux, "GET /boom", func(w http.ResponseWriter, r *http.Request) error { return errors.New("database on fire") })
	env.api.route(mux, "GET /gone", func(w http.ResponseWriter, r *http.Request) error { return store.ErrNotFound })
	env.api.route(mux, "GET /panic", func(w http.ResponseWriter, r *http.Request) error { panic("oops") })
	env.handler = env.api.recoverer(env.api.auth.RequireUser(jsonMux(mux)))

	matrix := []struct {
		who                *testClient
		read, write, admin int
	}{
		{owner, 200, 200, 200},
		{member, 200, 200, 403},
		{viewer, 200, 403, 403},
		{stranger, 404, 404, 404},
	}
	for _, m := range matrix {
		for name, want := range map[string]int{"read": m.read, "write": m.write, "admin": m.admin} {
			for _, path := range []string{"/projects/1/" + name, "/tasks/1/" + name} {
				resp := m.who.get(path)
				switch want {
				case 200:
					var got struct {
						ProjectID int64 `json:"project_id"`
						Role      string
					}
					resp.ok(t, 200, &got)
					if got.ProjectID != p.ID || got.Role == "" {
						t.Errorf("%s %s: %+v", m.who.Name, path, got)
					}
				case 403:
					resp.fail(t, 403, "forbidden")
				case 404:
					resp.fail(t, 404, "not_found")
				}
			}
		}
	}
	// Unknown and malformed ids are the same 404 as someone else's project.
	for _, path := range []string{"/projects/999/read", "/projects/abc/read", "/tasks/999/read", "/tasks/0/read"} {
		owner.get(path).fail(t, 404, "not_found")
	}
	owner.get("/gone").fail(t, 404, "not_found")
	if e := owner.get("/boom").fail(t, 500, "internal"); strings.Contains(e.Message, "fire") {
		t.Errorf("the cause leaked: %q", e.Message)
	}
	owner.get("/panic").fail(t, 500, "internal")
	_ = task
}

func TestSSEStream(t *testing.T) {
	env := newTestEnv(t)
	olga, max := env.user("Olga"), env.user("Max")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: "Paint the fence"})

	srv := httptest.NewServer(env.handler)
	defer srv.Close()
	stream := func(c *testClient) (<-chan string, context.CancelFunc) {
		reqCtx, cancel := context.WithCancel(context.Background())
		req, _ := http.NewRequestWithContext(reqCtx, "GET", srv.URL+Prefix+"/events", nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: c.token})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatalf("stream: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		lines := make(chan string, 64)
		go func() {
			defer close(lines)
			defer resp.Body.Close()
			sc := bufio.NewScanner(resp.Body)
			for sc.Scan() {
				lines <- sc.Text()
			}
		}()
		return lines, cancel
	}
	waitFor := func(lines <-chan string, prefix string) string {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("stream ended while waiting for %q", prefix)
				}
				if strings.HasPrefix(line, prefix) {
					return line
				}
			case <-deadline:
				t.Fatalf("timeout waiting for %q", prefix)
			}
		}
	}

	olgaLines, cancelOlga := stream(olga)
	maxLines, cancelMax := stream(max)
	defer cancelMax()
	waitFor(olgaLines, ": connected")
	waitFor(maxLines, ": connected")

	env.store.PublishTaskUpdated(ctx(), olga.ID, task)
	env.hub.PublishToUser(max.ID, "test.ping", map[string]any{"n": 1})
	waitFor(olgaLines, "event: task.updated")
	if data := waitFor(olgaLines, "data: "); !strings.Contains(data, `"title":"Paint the fence"`) || !strings.Contains(data, `"project_id":1`) || !strings.Contains(data, `"actor_id":1`) {
		t.Errorf("data line: %s", data)
	}
	// Max is not a member: he sees his own event and nothing of the project.
	if line := waitFor(maxLines, "event: "); line != "event: test.ping" {
		t.Errorf("Max got %q", line)
	}

	// A client that goes away is unsubscribed.
	cancelOlga()
	deadline := time.Now().Add(3 * time.Second)
	for env.hub.Subscribers() != 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := env.hub.Subscribers(); n != 1 {
		t.Errorf("subscribers = %d, want 1", n)
	}
}

func TestSPA(t *testing.T) {
	env := newTestEnv(t)
	anon := env.anonymous()
	index := "<!doctype html><title>BeeProject test</title>"

	for _, path := range []string{"//", "//login", "//p/BEE/board", "//t/BEE-42", "//index.html"} {
		resp := anon.get(path).ok(t, 200, nil)
		if resp.Body.String() != index || resp.Header().Get("Cache-Control") != "no-cache" || !strings.HasPrefix(resp.Header().Get("Content-Type"), "text/html") {
			t.Errorf("%s: %q %v", path, resp.Body.String(), resp.Header())
		}
	}
	asset := anon.get("//_app/immutable/start.abc.js").ok(t, 200, nil)
	if cc := asset.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" || !strings.Contains(asset.Header().Get("Content-Type"), "javascript") {
		t.Errorf("hashed asset: %v", asset.Header())
	}
	icon := anon.get("//favicon.svg").ok(t, 200, nil)
	etag := icon.Header().Get("ETag")
	if icon.Header().Get("Cache-Control") != "no-cache" || etag == "" || icon.Header().Get("Content-Type") != "image/svg+xml" {
		t.Errorf("icon: %v", icon.Header())
	}
	anon.request("GET", "//favicon.svg", nil, map[string]string{"If-None-Match": etag}).ok(t, 304, nil)
	if resp := anon.request("HEAD", "//p/BEE", nil, nil).ok(t, 200, nil); resp.Body.Len() != 0 {
		t.Error("HEAD has a body")
	}
	// Missing assets are 404s, not the app's HTML.
	for _, path := range []string{"//_app/immutable/old.123.js", "//missing.png", "//_app/nope"} {
		if resp := anon.get(path); resp.Code != 404 || strings.Contains(resp.Body.String(), "BeeProject") {
			t.Errorf("%s: %d %q", path, resp.Code, resp.Body.String())
		}
	}
	for _, path := range []string{"//../../etc/passwd", "//_app/../../secret"} {
		if resp := anon.get(path); strings.Contains(resp.Body.String(), "root:") {
			t.Errorf("%s escaped the frontend", path)
		}
	}
	if resp := anon.request("POST", "//p/BEE", nil, nil); resp.Code != 405 {
		t.Errorf("POST to the SPA: %d", resp.Code)
	}

	// Without a frontend build there is a placeholder that says so.
	for name, h := range map[string]http.Handler{"nil": newSPAHandler(nil, testBaseURL), "empty": newSPAHandler(testFrontendWithout("index.html"), testBaseURL)} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/p/BEE", nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "built without the web frontend") {
			t.Errorf("%s: %d %q", name, w.Code, w.Body.String())
		}
	}
}

func TestAbsoluteOpenGraph(t *testing.T) {
	const head = `<head>
		<meta property="og:title" content="BeeProject" />
		<meta property="og:image" content="/og-image.png" />
		<meta property="og:image:width" content="1200" />
		<link rel="icon" href="/favicon.svg" />
	</head>`
	tests := []struct {
		name, in, base string
		want, wantNot  []string
	}{
		{"image and url", head, "https://bee.example", []string{
			`<meta property="og:image" content="https://bee.example/og-image.png" />`,
			"\t\t<meta property=\"og:url\" content=\"https://bee.example/\" />\n\t\t<meta property=\"og:image\"",
			`<meta property="og:title" content="BeeProject" />`,
			`<meta property="og:image:width" content="1200" />`,
			`<link rel="icon" href="/favicon.svg" />`,
		}, []string{`content="/og-image.png"`}},
		{"base with a path and a trailing slash", head, "https://example.org/bee/", []string{
			`content="https://example.org/bee/og-image.png"`, `<meta property="og:url" content="https://example.org/bee/" />`,
		}, nil},
		{"an existing og:url is kept and completed",
			`<head><meta property="og:url" content="/"><meta property="og:image" content="https://cdn.example/x.png"></head>`, "https://bee.example",
			[]string{`<meta property="og:url" content="https://bee.example/">`, `content="https://cdn.example/x.png"`}, []string{"bee.example/https", `og:url" content="https://bee.example/" />`}},
		{"protocol-relative image stays", `<head><meta property="og:image" content="//cdn.example/x.png"></head>`, "https://bee.example",
			[]string{`content="//cdn.example/x.png"`}, nil},
		{"no image: og:url before </head>", `<head><title>x</title></head>`, "https://bee.example",
			[]string{"<meta property=\"og:url\" content=\"https://bee.example/\" />\n</head>"}, nil},
		{"the base URL is escaped", head, `https://bee.example/a"b$1`, []string{`content="https://bee.example/a&#34;b$1/og-image.png"`}, nil},
		{"no head", "<!doctype html><title>BeeProject test</title>", "https://bee.example", []string{"<!doctype html><title>BeeProject test</title>"}, []string{"og:url"}},
		{"no base URL", head, "", []string{`content="/og-image.png"`}, []string{"og:url"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(absoluteOpenGraph([]byte(tt.in), tt.base))
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in\n%s", want, got)
				}
			}
			for _, not := range tt.wantNot {
				if strings.Contains(got, not) {
					t.Errorf("unexpected %q in\n%s", not, got)
				}
			}
		})
	}

	// Through the server: the tags are rewritten once, for every path of the SPA.
	files := testFrontendWithout("index.html")
	files["index.html"] = &fstest.MapFile{Data: []byte("<!doctype html><html>" + head + "</html>")}
	h := newSPAHandler(files, "https://bee.example")
	for _, path := range []string{"/", "/p/BEE/board"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if body := w.Body.String(); !strings.Contains(body, `content="https://bee.example/og-image.png"`) || strings.Count(body, `property="og:url"`) != 1 {
			t.Errorf("%s: %s", path, body)
		}
	}
}

// The installed app names its shortcuts in the language the browser asks for.
func TestManifestLanguage(t *testing.T) {
	h := newSPAHandler(fstest.MapFS{
		"index.html":              {Data: []byte("<!doctype html>")},
		"manifest.webmanifest":    {Data: []byte(`{"lang":"en"}`)},
		"manifest.de.webmanifest": {Data: []byte(`{"lang":"de"}`)},
	}, testBaseURL)
	for header, want := range map[string]string{
		"":                                    "en",
		"de-DE,de;q=0.9,en-US;q=0.8,en;q=0.7": "de",
		"en-GB,en;q=0.9,de;q=0.8":             "en",
		"en;q=0.5, DE;q=0.9":                  "de",
		"fr-FR,fr;q=0.9,de;q=0.6,en;q=0.4":    "de",
		"fr":                                  "en",
		"de;q=0,en;q=0.1":                     "en",
		"de;q=x":                              "en",
	} {
		r := httptest.NewRequest("GET", "/manifest.webmanifest", nil)
		r.Header.Set("Accept-Language", header)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != `{"lang":"`+want+`"}` || w.Header().Get("Vary") != "Accept-Language" || w.Header().Get("ETag") == "" {
			t.Errorf("%q: %d %q %v", header, w.Code, w.Body.String(), w.Header())
		}
	}
}

func TestJobs(t *testing.T) {
	env := newTestEnv(t)
	ran := make(chan struct{}, 1)
	before := len(env.api.jobs) // the features register their own
	env.api.addJob("probe", time.Hour, func(context.Context) error {
		ran <- struct{}{}
		return nil
	})
	if len(env.api.jobs) != before+1 {
		t.Fatal("job not registered")
	}
	jobCtx, cancel := context.WithCancel(context.Background())
	cancel() // already stopped: Start must return at once and run nothing
	env.api.Start(jobCtx)
	select {
	case <-ran:
		t.Error("a job ran after the context was cancelled")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestRoutePatterns(t *testing.T) {
	for pattern, want := range map[string]bool{"GET /me": true, "POST /projects/{id}/tasks": true, "/me": false, "GET me": false, "GET": false, "": false} {
		if _, _, ok := cutPattern(pattern); ok != want {
			t.Errorf("cutPattern(%q) = %v", pattern, ok)
		}
	}
}

func TestContentSecurityPolicy(t *testing.T) {
	index := []byte(`<html><head><script>theme()</script><script src="/x.js"></script></head>
<body><script type="module">
start()
</script></body></html>`)
	csp := contentSecurityPolicy(index)
	hash := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	for _, want := range []string{
		"script-src 'self' " + hash("theme()") + " " + hash("\nstart()\n") + ";",
		"default-src 'self'", "object-src 'none'", "frame-ancestors 'none'", "base-uri 'none'",
		"img-src 'self' data: blob: https: http:", // external pictures in markdown stay possible (D-8)
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("policy lacks %q:\n%s", want, csp)
		}
	}
	if strings.Count(csp, "'sha256-") != 2 {
		t.Errorf("a script with src got a hash:\n%s", csp)
	}
	for _, bad := range []string{"'unsafe-eval'", "script-src 'self' 'unsafe-inline'", "script-src *"} {
		if strings.Contains(csp, bad) {
			t.Errorf("policy contains %q", bad)
		}
	}

	// The page and the frontend's files carry it; the API's own answers do not (uploads have a stricter one).
	env := newTestEnv(t)
	for _, path := range []string{"//", "//p/BEE/board", "//favicon.svg"} {
		if got := env.anonymous().request("GET", path, nil, nil).Header().Get("Content-Security-Policy"); !strings.HasPrefix(got, "default-src 'self'; script-src 'self'") {
			t.Errorf("%s: policy %q", path, got)
		}
	}
	if got := env.user("Olga").get("/me").Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("the API sends the page's policy: %q", got)
	}
}

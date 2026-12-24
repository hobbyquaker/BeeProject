package api

// The API test helper (roadmap item 3). It runs the real router on a temporary database:
//
//	env := newTestEnv(t)
//	olga := env.user("Olga")                       // a signed-in user
//	p := dbtest.Project(t, env.db, "BEE", olga.ID) // fixtures in plain SQL, see internal/db/dbtest
//	var got []store.TaskSummary
//	olga.get("/projects/1/tasks").ok(t, 200, &got)
//	olga.post("/projects/1/tasks", map[string]any{"title": ""}).fail(t, 422, "validation")
//	tap := olga.listen(); …; tap.expect(t, "task.created")

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/auth"
	"github.com/hobbyquaker/BeeProject/internal/config"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/events"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

const testBaseURL = "http://bee.test"

// testEnv is one API instance on a temporary database.
type testEnv struct {
	t       *testing.T
	cfg     *config.Config
	db      *sql.DB
	store   *store.Store
	hub     *events.Hub
	api     *API
	handler http.Handler
}

// testFrontend plays the built SPA in tests.
var testFrontend = fstest.MapFS{
	"index.html":                  {Data: []byte("<!doctype html><title>BeeProject test</title>")},
	"favicon.svg":                 {Data: []byte("<svg xmlns='http://www.w3.org/2000/svg'/>")},
	"_app/immutable/start.abc.js": {Data: []byte("console.log('bee')")},
	"_app/version.json":           {Data: []byte(`{"version":"1"}`)},
}

// newTestEnv starts the API with dev auth on, uploads in a temporary directory and a 1 MB
// upload limit. Logs are discarded unless the test runs with -v.
func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{Listen: ":0", DataDir: dir, BaseURL: testBaseURL, DevAuth: true, MaxUploadMB: 1}
	var logOut io.Writer = io.Discard
	if testing.Verbose() {
		logOut = testWriter{t}
	}
	log := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: slog.LevelError}))
	d := dbtest.Open(t)
	hub := events.NewHub()
	st := store.New(d, hub)
	env := &testEnv{t: t, cfg: cfg, db: d, store: st, hub: hub}
	env.api = New(cfg, st, hub, auth.New(cfg, st, log), log, testFrontend)
	env.handler = env.api.Handler()
	t.Cleanup(hub.Close)
	return env
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

// testClient is a user (or nobody) talking to the API.
type testClient struct {
	env   *testEnv
	ID    int64
	Name  string
	token string
}

// user creates a user with a session. The e-mail is <name>@example.test.
func (e *testEnv) user(name string) *testClient {
	e.t.Helper()
	id := dbtest.User(e.t, e.db, name)
	token, err := e.store.CreateSession(ctx(), id, time.Hour)
	if err != nil {
		e.t.Fatalf("session for %s: %v", name, err)
	}
	return &testClient{env: e, ID: id, Name: name, token: token}
}

// anonymous is a client without a session.
func (e *testEnv) anonymous() *testClient { return &testClient{env: e} }

// testResponse is a recorded response.
type testResponse struct {
	*httptest.ResponseRecorder
	method, path string
}

// request sends a request through the full middleware chain. Paths are relative to /api/v1
// unless they start with /api/, /auth/ or are otherwise absolute ("//" prefix: taken literally
// without the first slash, for the SPA: "//favicon.svg"). body: nil, a string or []byte (sent
// as is), an io.Reader, or anything else as JSON. Mutating requests carry a same-origin Origin
// unless headers say otherwise ("Origin": "" removes it).
func (c *testClient) request(method, path string, body any, headers map[string]string) *testResponse {
	c.env.t.Helper()
	switch {
	case strings.HasPrefix(path, "//"):
		path = path[1:]
	case strings.HasPrefix(path, "/api/"), strings.HasPrefix(path, "/auth/"):
	default:
		path = Prefix + path
	}
	var reader io.Reader
	contentType := ""
	switch b := body.(type) {
	case nil:
	case string:
		reader, contentType = strings.NewReader(b), "application/json"
	case []byte:
		reader, contentType = bytes.NewReader(b), "application/json"
	case io.Reader:
		reader = b
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			c.env.t.Fatalf("encode request body: %v", err)
		}
		reader, contentType = bytes.NewReader(raw), "application/json"
	}
	r := httptest.NewRequest(method, testBaseURL+path, reader)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if method != http.MethodGet && method != http.MethodHead {
		r.Header.Set("Origin", testBaseURL)
	}
	for k, v := range headers {
		if v == "" {
			r.Header.Del(k)
		} else {
			r.Header.Set(k, v)
		}
	}
	if c.token != "" {
		r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: c.token})
	}
	w := httptest.NewRecorder()
	c.env.handler.ServeHTTP(w, r)
	return &testResponse{ResponseRecorder: w, method: method, path: path}
}

func (c *testClient) get(path string) *testResponse { return c.request("GET", path, nil, nil) }
func (c *testClient) post(path string, body any) *testResponse {
	return c.request("POST", path, body, nil)
}
func (c *testClient) patch(path string, body any) *testResponse {
	return c.request("PATCH", path, body, nil)
}
func (c *testClient) put(path string, body any) *testResponse {
	return c.request("PUT", path, body, nil)
}
func (c *testClient) delete(path string) *testResponse { return c.request("DELETE", path, nil, nil) }

// upload posts a multipart form with one file part named "file" and the given other fields.
func (c *testClient) upload(path string, fields map[string]string, filename string, content []byte) *testResponse {
	c.env.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		c.env.t.Fatal(err)
	}
	part.Write(content)
	mw.Close()
	return c.request("POST", path, &buf, map[string]string{"Content-Type": mw.FormDataContentType()})
}

// ok checks the status and, if out is not nil, decodes the JSON body into it.
func (r *testResponse) ok(t *testing.T, status int, out any) *testResponse {
	t.Helper()
	if r.Code != status {
		t.Fatalf("%s %s: status %d, want %d; body: %s", r.method, r.path, r.Code, status, r.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(r.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: decode body: %v; body: %s", r.method, r.path, err, r.Body.String())
		}
	}
	return r
}

// fail checks that the response is the contract's error envelope with this status and code,
// and returns the decoded error (message, fields).
func (r *testResponse) fail(t *testing.T, status int, code string) testError {
	t.Helper()
	var body struct {
		Error testError `json:"error"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &body); err != nil || r.Code != status || body.Error.Code != code {
		t.Fatalf("%s %s: got %d %s, want %d with code %q", r.method, r.path, r.Code, strings.TrimSpace(r.Body.String()), status, code)
	}
	return body.Error
}

type testError struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields"`
}

// eventTap collects the SSE events a user would receive.
type eventTap struct {
	sub *events.Subscription
}

// listen subscribes to the user's events (the same hub subscription the SSE stream uses).
func (c *testClient) listen() *eventTap {
	sub := c.env.hub.Subscribe(c.ID)
	c.env.t.Cleanup(sub.Close)
	return &eventTap{sub: sub}
}

// next returns the next event, failing the test if none arrives within two seconds.
func (tap *eventTap) next(t *testing.T) (eventType string, data map[string]any) {
	t.Helper()
	select {
	case m, ok := <-tap.sub.C():
		if !ok {
			t.Fatal("event stream closed")
		}
		if err := json.Unmarshal(m.Data, &data); err != nil {
			t.Fatalf("event %s: %v", m.Type, err)
		}
		return m.Type, data
	case <-time.After(2 * time.Second):
		t.Fatal("no event arrived")
	}
	return "", nil
}

// expect returns the data of the next event, which must have the given type.
func (tap *eventTap) expect(t *testing.T, eventType string) map[string]any {
	t.Helper()
	got, data := tap.next(t)
	if got != eventType {
		t.Fatalf("event %s (%v), want %s", got, data, eventType)
	}
	return data
}

// all drains the events that have arrived so far and returns their types in order.
func (tap *eventTap) all() []string {
	var types []string
	for {
		select {
		case m, ok := <-tap.sub.C():
			if !ok {
				return types
			}
			types = append(types, m.Type)
		default:
			return types
		}
	}
}

// none fails the test if an event is waiting. Events are published synchronously before the
// response is written, so no sleep is needed after a request.
func (tap *eventTap) none(t *testing.T) {
	t.Helper()
	if got := tap.all(); len(got) > 0 {
		t.Fatalf("unexpected events: %v", got)
	}
}

func testFrontendWithout(name string) fstest.MapFS {
	out := fstest.MapFS{}
	for k, v := range testFrontend {
		if k != name {
			out[k] = v
		}
	}
	return out
}

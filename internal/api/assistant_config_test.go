package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// assistantEnv is a test instance where Olga is the admin and Jonas is not, with a scripted
// provider.
func assistantEnv(t *testing.T, script fakellm.Script) (env *testEnv, olga, jonas *testClient, fakeURL string) {
	t.Helper()
	env = newTestEnv(t)
	env.cfg.Admins = []string{"olga@example.test"}
	ts := httptest.NewServer(fakellm.New(script))
	t.Cleanup(ts.Close)
	return env, env.user("Olga"), env.user("Jonas"), ts.URL
}

func TestMeSaysAdmin(t *testing.T) {
	env, olga, jonas, _ := assistantEnv(t, fakellm.Script{})
	var me struct {
		ID    int64  `json:"id"`
		Email string `json:"email"`
		Admin *bool  `json:"admin"`
	}
	olga.get("/me").ok(t, 200, &me)
	if me.Admin == nil || !*me.Admin || me.ID != olga.ID || me.Email != "olga@example.test" {
		t.Fatalf("olga: %+v", me)
	}
	me.Admin = nil
	jonas.get("/me").ok(t, 200, &me)
	if me.Admin == nil || *me.Admin {
		t.Fatalf("jonas: %+v", me)
	}
	// the list of users says nothing about admins
	if body := olga.get("/users").Body.String(); strings.Contains(body, "admin") {
		t.Errorf("/users: %s", body)
	}
	// the address in BEE_ADMINS in another case (config lower-cases it; the account's is compared without case)
	env.cfg.Admins = []string{"jonas@example.test"}
	env.db.Exec(`UPDATE users SET email = 'Jonas@Example.Test' WHERE id = ?`, jonas.ID)
	jonas.get("/me").ok(t, 200, &me)
	if !*me.Admin {
		t.Error("the comparison minds the case")
	}
	// without BEE_ADMINS nobody is
	env.cfg.Admins = nil
	olga.get("/me").ok(t, 200, &me)
	if *me.Admin {
		t.Error("an admin without BEE_ADMINS")
	}
	olga.get("/assistant/config").fail(t, 403, "forbidden")
}

func TestAssistantConfigIsForAdmins(t *testing.T) {
	_, olga, jonas, fake := assistantEnv(t, fakellm.Script{})
	prov := map[string]any{"provider": map[string]any{"kind": "anthropic", "base_url": fake + "/anthropic", "key": "k-0123456789"}}
	jonas.get("/assistant/config").fail(t, 403, "forbidden")
	jonas.put("/assistant/config", map[string]any{"providers": []any{}}).fail(t, 403, "forbidden")
	jonas.post("/assistant/models", prov).fail(t, 403, "forbidden")
	jonas.post("/assistant/test", prov).fail(t, 403, "forbidden")
	olga.env.anonymous().get("/assistant/status").fail(t, 401, "unauthorized")

	// everybody sees the status: off until an admin sets a provider up
	var st assistant.Status
	jonas.get("/assistant/status").ok(t, 200, &st)
	if st.Ready || st.Provider != nil || st.WriteAccess != "ask" || !st.WikiAccess || !st.SharedNotes || st.WebAccess {
		t.Fatalf("status: %+v", st)
	}
	var v assistant.ConfigView
	olga.get("/assistant/config").ok(t, 200, &v)
	if v.Ready || len(v.Providers) != 0 || len(v.Kinds) != 4 || v.WriteAccess != "ask" || v.Limits.Providers != 8 {
		t.Fatalf("empty config: %+v", v)
	}
}

func TestAssistantConfigRoundTrip(t *testing.T) {
	const key = "sk-ant-secret-0123456789"
	env, olga, jonas, fake := assistantEnv(t, fakellm.Script{Key: key, Rules: []fakellm.Rule{{When: "OK", Reply: fakellm.Reply{Text: "OK"}}}})
	tap := jonas.listen()
	base := fake + "/anthropic"
	res := olga.put("/assistant/config", map[string]any{
		"providers":    []any{map[string]any{"label": "Claude", "kind": "anthropic", "base_url": base, "key": key, "model": "claude-opus-5-6", "effort": "low"}},
		"daily_limit":  100000,
		"write_access": "always",
		"wiki_access":  false,
		"web":          map[string]any{"access": true, "allowed_domains": []string{"obi.de"}, "max_searches": 4},
	})
	var v assistant.ConfigView
	res.ok(t, 200, &v)
	if strings.Contains(res.Body.String(), key) || strings.Contains(res.Body.String(), "secret") {
		t.Fatalf("the answer holds the key: %s", res.Body)
	}
	if len(v.Providers) != 1 || v.Providers[0].ID != "p1" || !v.Providers[0].HasKey || v.Default != "p1" || !v.Ready || v.WriteAccess != "always" || v.WikiAccess ||
		!v.Web.Access || v.Web.MaxSearches != 4 || v.DailyLimit != 100000 || !v.Providers[0].Plain || v.Providers[0].Effort != "low" {
		t.Fatalf("view: %+v", v)
	}
	// the file is the server's alone, in the data directory, not in the database
	info, err := os.Stat(filepath.Join(env.cfg.DataDir, assistant.ConfigFile))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v", err)
	}
	// everybody learns that the assistant is there, and nothing of the key or the address
	ev := tap.expect(t, "assistant.status")
	if ev["ready"] != true || ev["write_access"] != "always" || ev["web_access"] != true {
		t.Errorf("event: %v", ev)
	}
	st := jonas.get("/assistant/status")
	var status assistant.Status
	st.ok(t, 200, &status)
	if !status.Ready || status.Provider == nil || status.Provider.Label != "Claude" || status.Provider.Model != "claude-opus-5-6" || status.Provider.Kind != "anthropic" ||
		status.WriteAccess != "always" || status.WikiAccess || !status.WebAccess || status.Usage.Limit != 100000 {
		t.Fatalf("status: %+v", status)
	}
	for _, secret := range []string{key, "secret", "127.0.0.1", "base_url", "obi.de", "instructions"} {
		if strings.Contains(st.Body.String(), secret) {
			t.Errorf("the status holds %q: %s", secret, st.Body)
		}
	}

	// the test and the model list work with the stored key (the form sends none)
	form := map[string]any{"provider": map[string]any{"id": "p1", "kind": "anthropic", "base_url": base, "model": "claude-opus-5-6"}}
	var probe assistant.ProbeResult
	olga.post("/assistant/test", form).ok(t, 200, &probe)
	if !probe.OK || probe.Model != "claude-opus-5-6" {
		t.Fatalf("test: %+v", probe)
	}
	olga.post("/assistant/models", form).ok(t, 200, &probe)
	if !probe.OK || len(probe.Models) != 2 {
		t.Fatalf("models: %+v", probe)
	}
	// an unsaved form with a wrong key: a named failure, in an answer of status 200
	olga.post("/assistant/test", map[string]any{"provider": map[string]any{"kind": "openrouter", "base_url": fake + "/openai/v1", "key": "wrong-0123456789"}}).ok(t, 200, &probe)
	if probe.OK || probe.Code != llm.CodeAuth || probe.Status != 401 {
		t.Fatalf("wrong key: %+v", probe)
	}
	// the stored key does not follow the form to another address
	e := olga.post("/assistant/test", map[string]any{"provider": map[string]any{"id": "p1", "kind": "anthropic", "base_url": "https://elsewhere.example"}}).fail(t, 422, "validation")
	if e.Fields["key"] == "" {
		t.Errorf("fields: %v", e.Fields)
	}
	e = olga.post("/assistant/models", map[string]any{"provider": map[string]any{"kind": "openai-compatible", "base_url": "http://169.254.169.254/"}}).fail(t, 422, "validation")
	if e.Fields["base_url"] == "" {
		t.Errorf("fields: %v", e.Fields)
	}

	// a change that the status does not show sends no event; one that it shows does
	olga.put("/assistant/config", map[string]any{"providers": []any{map[string]any{"id": "p1", "label": "Claude", "kind": "anthropic", "base_url": base, "model": "claude-opus-5-6"}},
		"shared_instructions": "Wir duzen uns."}).ok(t, 200, &v)
	if !v.Providers[0].HasKey || v.SharedInstructions != "Wir duzen uns." || v.WriteAccess != "always" {
		t.Fatalf("kept: %+v", v)
	}
	olga.put("/assistant/config", map[string]any{"providers": []any{}}).ok(t, 200, &v)
	if v.Ready || len(v.Providers) != 0 {
		t.Fatalf("removed: %+v", v)
	}
	if ev := tap.expect(t, "assistant.status"); ev["ready"] != false {
		t.Errorf("event after removing the provider: %v", ev)
	}

	// refused settings name their field
	e = olga.put("/assistant/config", map[string]any{"providers": []any{map[string]any{"kind": "openai-compatible"}}}).fail(t, 422, "validation")
	if e.Fields["providers.0.base_url"] == "" {
		t.Errorf("fields: %v", e.Fields)
	}
	olga.put("/assistant/config", map[string]any{"providers": []any{}, "write_access": "yes"}).fail(t, 422, "validation")
	var raw map[string]json.RawMessage
	olga.get("/assistant/config").ok(t, 200, &raw)
	for _, k := range []string{"providers", "default", "daily_limit", "write_access", "wiki_access", "shared_notes", "shared_instructions", "web", "ready", "usage", "kinds", "efforts", "default_effort", "write_modes", "limits", "prices_date", "defaults_date"} {
		if _, ok := raw[k]; !ok {
			t.Errorf("config lacks %s", k)
		}
	}
}

func TestFakeLLMMount(t *testing.T) {
	env := newTestEnv(t)
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, httptest.NewRequest("GET", FakeLLMPath+"/fake/script", nil))
	if strings.Contains(rec.Body.String(), `"rules"`) {
		t.Fatalf("the fake model is mounted without BEE_DEV_FAKE_LLM: %s", rec.Body)
	}
	env.cfg.FakeLLM = true
	h := env.api.Handler()
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", FakeLLMPath+"/fake/script", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"rules"`) {
		t.Fatalf("mounted: %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", FakeLLMPath+"/anthropic/v1/models", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "claude") {
		t.Fatalf("models: %d %s", rec.Code, rec.Body)
	}
}

// Mounted behind the server's middleware the fake streams like a provider: the first piece is there
// while the answer is still going on.
func TestFakeLLMMountStreams(t *testing.T) {
	env := newTestEnv(t)
	env.cfg.FakeLLM = true
	ts := httptest.NewServer(env.api.Handler())
	defer ts.Close()
	client := &http.Client{Timeout: 10 * time.Second} // of a hanging answer that is never flushed
	send := func(ctx context.Context, method, path, body string) *http.Response {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, ts.URL+FakeLLMPath+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp
	}
	send(t.Context(), "PUT", "/fake/script", `{"rules":[{"when":"","reply":{"text":"first second","chunk":6,"hang":true}}]}`).Body.Close()
	for _, path := range []string{"/anthropic/v1/messages", "/openai/v1/chat/completions"} {
		ctx, cancel := context.WithCancel(t.Context())
		resp := send(ctx, "POST", path, `{"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
		lines, got := bufio.NewScanner(resp.Body), false
		for !got && lines.Scan() {
			got = strings.Contains(lines.Text(), "first ")
		}
		if !got {
			t.Errorf("%s: the first piece of a hanging answer did not arrive: %v", path, lines.Err())
		}
		cancel()
		resp.Body.Close()
	}
}

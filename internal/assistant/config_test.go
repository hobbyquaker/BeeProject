package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

func ptr[T any](v T) *T { return &v }

// logs collects what the settings log.
type logs struct{ lines []string }

func (l *logs) logf(format string, args ...any) {
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}
func (l *logs) String() string { return strings.Join(l.lines, "\n") }

func open(t *testing.T, dir string) (*Settings, *logs) {
	t.Helper()
	l := &logs{}
	return OpenSettings(dir, Options{Log: l.logf}), l
}

func fieldOf(err error) string {
	if ce, ok := err.(*ConfigError); ok {
		return ce.Field
	}
	return fmt.Sprint("not a ConfigError: ", err)
}

func TestSettingsFile(t *testing.T) {
	dir := t.TempDir()
	s, _ := open(t, dir)
	if s.Ready() || s.WriteAccess() != WriteAsk || !s.WikiAccess() || !s.SharedNotes() || s.Status().WebAccess {
		t.Fatalf("defaults: %+v", s.Status())
	}
	const key = "sk-ant-secret-0123456789"
	err := s.Set(ConfigInput{Providers: []ProviderInput{
		{Label: "Claude", Kind: llm.KindAnthropic, Key: ptr(key)},
		{ID: "local", Kind: llm.KindCompatible, BaseURL: "http://ollama.lan:11434/v1/", Model: "llama3.1:8b"},
	}, DailyLimit: ptr(500000), WriteAccess: ptr(WriteAlways), WikiAccess: ptr(false), SharedInstructions: ptr("  Wir duzen uns.  "),
		Web: &WebInput{Access: ptr(true), BlockedDomains: &[]string{"https://Spam.Example/", "spam.example", ""}, MaxSearches: ptr(3)}})
	if err != nil {
		t.Fatal(err)
	}
	// the file: readable by the server only, with the key; nothing else in the directory
	path := filepath.Join(dir, ConfigFile)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v", info.Mode(), err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), key) {
		t.Errorf("the key is not in the file: %s", data)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}
	// what pages see never holds the key
	for name, v := range map[string]any{"view": s.View(), "status": s.Status()} {
		b, _ := json.Marshal(v)
		if strings.Contains(string(b), key) || strings.Contains(string(b), "secret") {
			t.Errorf("the %s holds the key: %s", name, b)
		}
		if name == "status" && (strings.Contains(string(b), "ollama") || strings.Contains(string(b), "duzen") || strings.Contains(string(b), "spam.example")) {
			t.Errorf("the status says too much: %s", b)
		}
	}
	// read again
	s, _ = open(t, dir)
	v := s.View()
	if len(v.Providers) != 2 || v.Default != "p1" || !v.Providers[0].HasKey || !v.Providers[0].Usable || !v.Providers[0].Web || v.Providers[0].Plain ||
		v.Providers[1].ID != "local" || v.Providers[1].BaseURL != "http://ollama.lan:11434/v1" || v.Providers[1].HasKey || v.Providers[1].Web || !v.Providers[1].Usable {
		t.Fatalf("providers: %+v", v.Providers)
	}
	if v.DailyLimit != 500000 || v.WriteAccess != WriteAlways || v.WikiAccess || !v.SharedNotes || v.SharedInstructions != "Wir duzen uns." ||
		!v.Web.Access || len(v.Web.BlockedDomains) != 1 || v.Web.BlockedDomains[0] != "spam.example" || v.Web.MaxSearches != 3 || len(v.Web.AllowedDomains) != 0 || !v.Ready {
		t.Fatalf("view: %+v", v)
	}
	if len(v.Kinds) != 4 || v.Kinds[0].Kind != llm.KindAnthropic || !v.Kinds[0].Web || v.Kinds[1].Web || v.Kinds[0].Model == "" || v.PricesDate == "" || v.DefaultsDate == "" {
		t.Errorf("kinds: %+v", v.Kinds)
	}
	st := s.Status()
	if !st.Ready || st.Provider == nil || st.Provider.Label != "Claude" || st.Provider.Model != llm.DefaultModel(llm.KindAnthropic) || !st.WebAccess || st.WriteAccess != WriteAlways || st.WikiAccess {
		t.Fatalf("status: %+v", st)
	}
	p, _ := s.Provider("")
	cfg := s.LLMConfig(p, "ua")
	if cfg.Key != key || cfg.Web == nil || cfg.Web.MaxUses != 3 || len(cfg.Web.BlockedDomains) != 1 || cfg.UserAgent != "ua" {
		t.Fatalf("llm config: %+v", cfg)
	}
	local, _ := s.Provider("local")
	if s.LLMConfig(local, "").Web != nil {
		t.Error("a local model got web tools")
	}

	// a field that is absent keeps its value; the key stays without being sent
	keep := []ProviderInput{{ID: "p1", Label: "Claude", Kind: llm.KindAnthropic}, {ID: "local", Kind: llm.KindCompatible, BaseURL: "http://ollama.lan:11434/v1", Model: "llama3.1:8b"}}
	if err := s.Set(ConfigInput{Providers: keep, Default: "local"}); err != nil {
		t.Fatal(err)
	}
	v = s.View()
	if !v.Providers[0].HasKey || v.WriteAccess != WriteAlways || v.WikiAccess || !v.Web.Access || v.DailyLimit != 500000 || v.Default != "local" {
		t.Fatalf("kept: %+v", v)
	}
	if st := s.Status(); !st.Ready || st.WebAccess || st.Provider.Kind != llm.KindCompatible || st.Provider.Label != llm.KindCompatible {
		t.Fatalf("status with the local model: %+v", st)
	}
	// "" removes the key: the provider is no longer usable
	keep[0].Key = ptr("")
	if err := s.Set(ConfigInput{Providers: keep, Default: "p1"}); err != nil {
		t.Fatal(err)
	}
	if s.Ready() || s.View().Providers[0].HasKey || s.Status().Provider != nil {
		t.Fatalf("after removing the key: %+v", s.View())
	}
	// everything back to the defaults: no file
	if err := s.Set(ConfigInput{DailyLimit: ptr(0), WriteAccess: ptr(WriteAsk), WikiAccess: ptr(true), SharedInstructions: ptr(""),
		Web: &WebInput{Access: ptr(false), BlockedDomains: &[]string{}, MaxSearches: ptr(DefaultWebSearches)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("an empty configuration left a file: %v", err)
	}
}

func TestSettingsRefused(t *testing.T) {
	s, _ := open(t, t.TempDir())
	many := make([]ProviderInput, MaxProviders+1)
	for i := range many {
		many[i] = ProviderInput{Kind: llm.KindAnthropic}
	}
	both := &WebInput{AllowedDomains: &[]string{"a.example"}, BlockedDomains: &[]string{"b.example"}}
	for _, c := range []struct {
		name  string
		in    ConfigInput
		field string
	}{
		{"too many", ConfigInput{Providers: many}, "providers"},
		{"kind", ConfigInput{Providers: []ProviderInput{{Kind: "gemini"}}}, "providers.0.kind"},
		{"effort", ConfigInput{Providers: []ProviderInput{{Kind: llm.KindAnthropic, Effort: "extreme"}}}, "providers.0.effort"},
		{"no address", ConfigInput{Providers: []ProviderInput{{Kind: llm.KindAnthropic}, {Kind: llm.KindCompatible}}}, "providers.1.base_url"},
		{"http to the world", ConfigInput{Providers: []ProviderInput{{Kind: llm.KindCompatible, BaseURL: "http://example.com/v1"}}}, "providers.0.base_url"},
		{"metadata", ConfigInput{Providers: []ProviderInput{{Kind: llm.KindCompatible, BaseURL: "http://169.254.169.254/latest"}}}, "providers.0.base_url"},
		{"credentials in the address", ConfigInput{Providers: []ProviderInput{{Kind: llm.KindCompatible, BaseURL: "https://u:p@example.com/v1"}}}, "providers.0.base_url"},
		{"key with a blank", ConfigInput{Providers: []ProviderInput{{Kind: llm.KindAnthropic, Key: ptr("a b")}}}, "providers.0.key"},
		{"id", ConfigInput{Providers: []ProviderInput{{ID: "A B", Kind: llm.KindAnthropic}}}, "providers"},
		{"twice", ConfigInput{Providers: []ProviderInput{{ID: "x", Kind: llm.KindAnthropic}, {ID: "x", Kind: llm.KindAnthropic}}}, "providers"},
		{"default", ConfigInput{Providers: []ProviderInput{{ID: "x", Kind: llm.KindAnthropic}}, Default: "y"}, "default"},
		{"limit", ConfigInput{DailyLimit: ptr(-1)}, "daily_limit"},
		{"write", ConfigInput{WriteAccess: ptr("sometimes")}, "write_access"},
		{"instructions", ConfigInput{SharedInstructions: ptr(strings.Repeat("ä", MaxInstructions+1))}, "shared_instructions"},
		{"both lists", ConfigInput{Web: both}, "web.blocked_domains"},
		{"domain", ConfigInput{Web: &WebInput{AllowedDomains: &[]string{"not a domain"}}}, "web.allowed_domains"},
		{"wildcard", ConfigInput{Web: &WebInput{BlockedDomains: &[]string{"*.example.org"}}}, "web.blocked_domains"},
		{"searches", ConfigInput{Web: &WebInput{MaxSearches: ptr(MaxWebSearches + 1)}}, "web.max_searches"},
		{"no searches", ConfigInput{Web: &WebInput{MaxSearches: ptr(0)}}, "web.max_searches"},
		{"pages", ConfigInput{Web: &WebInput{MaxPages: ptr(MaxWebFetches + 1)}}, "web.max_pages"},
		{"no pages", ConfigInput{Web: &WebInput{MaxPages: ptr(0)}}, "web.max_pages"},
		{"short page", ConfigInput{Web: &WebInput{PageTokens: ptr(MinPageTokens - 1)}}, "web.page_tokens"},
		{"long page", ConfigInput{Web: &WebInput{PageTokens: ptr(MaxPageTokens + 1)}}, "web.page_tokens"},
	} {
		if err := s.Set(c.in); err == nil || fieldOf(err) != c.field {
			t.Errorf("%s: %v (field %s), want field %s", c.name, err, fieldOf(err), c.field)
		}
	}
	if len(s.View().Providers) != 0 {
		t.Error("a refused change was kept")
	}
	if err := s.Set(ConfigInput{SharedInstructions: ptr(strings.Repeat("ä", MaxInstructions)), Web: &WebInput{AllowedDomains: &[]string{"obi.de", "docs.example.org/handbuch"}}}); err != nil {
		t.Errorf("at the limit: %v", err)
	}
}

// A key belongs to the address it was entered for: nobody moves it to another server without
// knowing it.
func TestKeyStaysWithItsAddress(t *testing.T) {
	s, _ := open(t, t.TempDir())
	const key = "sk-or-secret-0123456789"
	if err := s.Set(ConfigInput{Providers: []ProviderInput{{ID: "or", Kind: llm.KindOpenRouter, Key: ptr(key)}}}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]ProviderInput{
		"another address": {ID: "or", Kind: llm.KindOpenRouter, BaseURL: "https://evil.example/v1"},
		"another kind":    {ID: "or", Kind: llm.KindCompatible, BaseURL: "https://evil.example/v1", Model: "m"},
	} {
		if p, err := s.Resolve(in); err == nil || fieldOf(err) != "key" || p.Key != "" {
			t.Errorf("%s: the key moved along: %v", name, err)
		}
		if err := s.Set(ConfigInput{Providers: []ProviderInput{in}}); err == nil || fieldOf(err) != "providers.0.key" {
			t.Errorf("%s saved: %v", name, err)
		}
	}
	// with the key typed again it is a deliberate change; the model and the name change freely
	if _, err := s.Resolve(ProviderInput{ID: "or", Kind: llm.KindOpenRouter, BaseURL: "https://proxy.example/v1", Key: ptr("another-key")}); err != nil {
		t.Error(err)
	}
	if p, err := s.Resolve(ProviderInput{ID: "or", Kind: llm.KindOpenRouter, BaseURL: llm.DefaultBase(llm.KindOpenRouter), Model: "x/y", Label: "new"}); err != nil || p.Key != key {
		t.Errorf("same address: %v", err)
	}
	// a new provider (no id) never gets a stored key
	if p, _ := s.Resolve(ProviderInput{Kind: llm.KindOpenRouter}); p.Key != "" {
		t.Error("a new provider got a stored key")
	}
}

func TestDamagedFile(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ConfigFile), []byte(`{"providers":[{"id":"p1","kind":"anthropic","key":"sk-ant-secret-0123456789"`), 0o600)
	s, l := open(t, dir)
	if s.Ready() || len(l.lines) != 1 || strings.Contains(l.String(), "secret") {
		t.Fatalf("ready %v, log %q", s.Ready(), l.String())
	}
}

func TestUsage(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 23, 22, 30, 0, 0, time.UTC) // 23:30 in Berlin
	berlin, _ := time.LoadLocation("Europe/Berlin")
	o := Options{Location: berlin, Now: func() time.Time { return now }}
	s := OpenSettings(dir, o)
	if u := s.Usage(); u.Day != "2026-12-23" || u.Tokens != 0 || u.Cost != nil || u.LimitReached {
		t.Fatalf("empty: %+v", u)
	}
	if err := s.Set(ConfigInput{DailyLimit: ptr(1000)}); err != nil {
		t.Fatal(err)
	}
	s.AddUsage(llm.Usage{Input: 300, Output: 100, CacheRead: 200, WebSearches: 2}, ptr(0.25))
	s.AddUsage(llm.Usage{Input: 100}, nil)
	if u := s.Usage(); u.Tokens != 700 || u.Cost == nil || *u.Cost != 0.25 || u.WebSearches != 2 || u.Limit != 1000 || u.LimitReached || s.LimitReached() {
		t.Fatalf("counted: %+v", u)
	}
	if info, err := os.Stat(filepath.Join(dir, UsageFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("usage file: %v", err)
	}
	// a restart does not hand out a second allowance
	s = OpenSettings(dir, o)
	s.AddUsage(llm.Usage{Output: 300}, ptr(0.5))
	if u := s.Usage(); u.Tokens != 1000 || *u.Cost != 0.75 || !u.LimitReached || !s.Status().Usage.LimitReached {
		t.Fatalf("after a restart: %+v", u)
	}
	// midnight in the instance's time zone, not in UTC
	now = now.Add(31 * time.Minute)
	if u := s.Usage(); u.Day != "2026-12-24" || u.Tokens != 0 || u.Cost != nil || u.LimitReached {
		t.Fatalf("next day: %+v", u)
	}
	// a damaged file counts as nothing used
	_ = os.WriteFile(filepath.Join(dir, UsageFile), []byte("{"), 0o600)
	if u := OpenSettings(dir, o).Usage(); u.Tokens != 0 {
		t.Fatalf("damaged: %+v", u)
	}
}

func TestProbeAndModels(t *testing.T) {
	const key = "k-0123456789"
	f := fakellm.New(fakellm.Script{Key: key, Rules: []fakellm.Rule{{When: "OK", Reply: fakellm.Reply{Text: "OK", Usage: &fakellm.Usage{Input: 20, Output: 2}}}},
		Models: []fakellm.Model{{ID: "claude-opus-5-6", Name: "Claude Opus 5.6", Context: 1000000}, {ID: "bad id with spaces"}, {ID: "<script>"}, {ID: "llama3.1:8b"}}})
	ts := httptest.NewServer(f)
	defer ts.Close()
	s, l := open(t, t.TempDir())
	for _, kind := range llm.Kinds {
		base := ts.URL + "/openai/v1"
		if kind == llm.KindAnthropic {
			base = ts.URL + "/anthropic"
		}
		p := ProviderConfig{Kind: kind, BaseURL: base, Key: key, Model: "m"}
		prov, err := llm.New(s.LLMConfig(p, "test"))
		if err != nil {
			t.Fatal(err)
		}
		res := s.Probe(context.Background(), prov, p)
		if !res.OK || res.Code != "" || res.Model != "m" || res.Usage == nil || res.Usage.Tokens() != 22 {
			t.Errorf("%s probe: %+v", kind, res)
		}
		if b, _ := json.Marshal(res); strings.Contains(string(b), `"text"`) {
			t.Errorf("the probe returns the model's text: %s", b)
		}
		ms := s.Models(context.Background(), prov, p)
		if !ms.OK || len(ms.Models) != 2 || ms.Models[0].Name != "" {
			t.Errorf("%s models: %+v", kind, ms)
		}
		// the wrong key
		p.Key = "wrong-key-0123456789"
		prov, _ = llm.New(s.LLMConfig(p, "test"))
		if res := s.Probe(context.Background(), prov, p); res.OK || res.Code != llm.CodeAuth || res.Status != 401 || res.Message != plain[llm.CodeAuth] {
			t.Errorf("%s wrong key: %+v", kind, res)
		}
		if res := s.Models(context.Background(), prov, p); res.OK || res.Code != llm.CodeAuth || len(res.Models) != 0 {
			t.Errorf("%s models with the wrong key: %+v", kind, res)
		}
	}
	// the tests counted as usage
	if u := s.Usage(); u.Tokens != 22*len(llm.Kinds) {
		t.Errorf("usage: %+v", u)
	}
	if strings.Contains(l.String(), key) || strings.Contains(l.String(), "wrong-key") {
		t.Errorf("a key in the log: %s", l)
	}
}

// "Verbindung testen" and "Liste laden" against something that is no model server: a service
// of the household's network that answers with its own content, and one that echoes the key.
// Nothing of what it wrote reaches the page, and the key reaches neither page nor log.
func TestProbeDoesNotReadOtherServices(t *testing.T) {
	const key = "sk-secret-0123456789"
	const private = "PRIVATE-ROUTER-PAGE admin password hunter2"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("x-api-key") + r.Header.Get("Authorization")
		switch {
		case strings.Contains(r.URL.Path, "/json/"):
			w.Header().Set("Content-Type", "application/json")
			status := http.StatusOK
			if strings.Contains(r.URL.Path, "/denied/") {
				status = http.StatusForbidden
			}
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": private + " " + got}, "data": []any{map[string]any{"id": private}, map[string]any{"id": "ok-model", "name": private}}})
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, private, " ", got)
		}
	}))
	defer ts.Close()
	s, l := open(t, t.TempDir())
	for _, kind := range llm.Kinds {
		for _, path := range []string{"/page", "/json/ok", "/json/denied/x"} {
			p := ProviderConfig{Kind: kind, BaseURL: ts.URL + path, Key: key, Model: "m"}
			prov, err := llm.New(s.LLMConfig(p, "test"))
			if err != nil {
				t.Fatal(err)
			}
			for name, res := range map[string]ProbeResult{"test": s.Probe(context.Background(), prov, p), "models": s.Models(context.Background(), prov, p)} {
				b, _ := json.Marshal(res)
				if strings.Contains(string(b), "PRIVATE") || strings.Contains(string(b), "hunter2") || strings.Contains(string(b), key) {
					t.Errorf("%s %s %s leaks: %s", kind, path, name, b)
				}
				if name == "test" && (res.OK || res.Code == "" || res.Message == "") {
					t.Errorf("%s %s test: %+v", kind, path, res)
				}
				if res.OK && (len(res.Models) != 1 || res.Models[0].ID != "ok-model" || res.Models[0].Name != "") {
					t.Errorf("%s %s models: %+v", kind, path, res)
				}
			}
		}
	}
	if strings.Contains(l.String(), key) {
		t.Errorf("the key is in the log: %s", l)
	}
	if !strings.Contains(l.String(), "[key]") {
		t.Errorf("the log does not show the redaction at work: %s", l)
	}

	// a provider at its kind's own address is quoted, without the key
	p := ProviderConfig{Kind: llm.KindAnthropic, Key: key}
	res := failure(p, &llm.Error{Code: llm.CodeAuth, Status: 401, Msg: "invalid x-api-key " + key})
	if res.Message != "invalid x-api-key [key]" || res.Status != 401 || res.Model != llm.DefaultModel(llm.KindAnthropic) {
		t.Errorf("trusted failure: %+v", res)
	}
}

// The bounds of web research: searches and pages of one answer, and the length a page is cut at.
// The defaults are not written to the file, so a later change of a default reaches the instance.
func TestWebBounds(t *testing.T) {
	s := OpenSettings(t.TempDir(), Options{})
	anthropic := ProviderConfig{Kind: llm.KindAnthropic}
	if s.WebTools(anthropic) != nil {
		t.Fatal("web tools without web access")
	}
	if err := s.Set(ConfigInput{Web: &WebInput{Access: ptr(true)}}); err != nil {
		t.Fatal(err)
	}
	if w := s.WebTools(anthropic); w == nil || w.MaxUses != DefaultWebSearches || w.MaxFetches != DefaultWebFetches || w.MaxContentTokens != llm.DefaultPageTokens {
		t.Fatalf("the defaults: %+v", w)
	}
	if v := s.View(); v.Web.MaxPages != DefaultWebFetches || v.Web.PageTokens != llm.DefaultPageTokens || v.Limits.WebPages != MaxWebFetches || v.Limits.MaxPageTokens != MaxPageTokens {
		t.Fatalf("the view: %+v %+v", v.Web, v.Limits)
	}
	if err := s.Set(ConfigInput{Web: &WebInput{MaxPages: ptr(3), PageTokens: ptr(20000)}}); err != nil {
		t.Fatal(err)
	}
	if w := s.WebTools(anthropic); w.MaxUses != DefaultWebSearches || w.MaxFetches != 3 || w.MaxContentTokens != 20000 {
		t.Fatalf("set: %+v", w)
	}
	if c := s.Config(); c.Web.MaxPages != 3 || c.Web.PageTokens != 20000 {
		t.Fatalf("stored: %+v", c.Web)
	}
	if err := s.Set(ConfigInput{Web: &WebInput{MaxPages: ptr(DefaultWebFetches), PageTokens: ptr(llm.DefaultPageTokens)}}); err != nil {
		t.Fatal(err)
	}
	if c := s.Config(); c.Web.MaxPages != 0 || c.Web.PageTokens != 0 {
		t.Fatalf("the defaults are stored: %+v", c.Web)
	}
}

// Whether files can be attached: always with Anthropic and OpenAI; with a router or a server of
// one's own the admin says whether the model can look at pictures, and a page that does not know
// the switch leaves it alone.
func TestPicturesSwitch(t *testing.T) {
	s := OpenSettings(t.TempDir(), Options{MaxUploadMB: 25})
	key, yes, no := "sk-test-1", true, false
	for _, c := range []struct {
		kind string
		set  *bool
		want string
	}{
		{llm.KindAnthropic, &no, "image pdf text"}, {llm.KindOpenRouter, nil, "image pdf text"}, {llm.KindOpenRouter, &no, ""},
		{llm.KindOpenRouter, nil, ""}, {llm.KindCompatible, nil, ""}, {llm.KindCompatible, &yes, "image text"}, {llm.KindCompatible, nil, "image text"},
	} {
		in := ProviderInput{ID: "p1", Kind: c.kind, Key: &key, Model: "some-model", Pictures: c.set}
		if c.kind == llm.KindCompatible {
			in.BaseURL = "http://localhost:11434/v1"
		}
		if err := s.Set(ConfigInput{Providers: []ProviderInput{in}}); err != nil {
			t.Fatal(err)
		}
		if st := s.Status(); strings.Join(st.Attachments, " ") != c.want || st.MaxFileMB != 25 || st.MaxFiles != MaxAttachments {
			t.Errorf("%s: %+v, want %q", c.kind, st, c.want)
		}
	}
}

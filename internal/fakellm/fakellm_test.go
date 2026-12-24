package fakellm

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScriptRoutes(t *testing.T) {
	s := New(Script{})
	ts := httptest.NewServer(s)
	defer ts.Close()
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/x/fake/script", strings.NewReader(`{"rules":[{"when":"a","reply":{"text":"b"}}]}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatal(err, resp.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodPut, ts.URL+"/x/fake/script", strings.NewReader(`{`))
	if resp, _ = http.DefaultClient.Do(req); resp.StatusCode != http.StatusBadRequest {
		t.Fatal(resp.StatusCode)
	}
	if resp, _ = http.Get(ts.URL + "/x/fake/script"); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	http.Post(ts.URL+"/x/openai/chat/completions", "application/json", strings.NewReader(`{"messages":[{"role":"user","content":"a"}]}`))
	if len(s.Requests()) != 1 {
		t.Fatal("requests")
	}
	req, _ = http.NewRequest(http.MethodDelete, ts.URL+"/x/fake/requests", nil)
	http.DefaultClient.Do(req)
	if len(s.Requests()) != 0 {
		t.Fatal("reset")
	}
	if resp, _ = http.Get(ts.URL + "/x/fake/requests"); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	if resp, _ = http.Get(ts.URL + "/nothing"); resp.StatusCode != 404 {
		t.Fatal(resp.StatusCode)
	}
}

func TestLastUser(t *testing.T) {
	text, _ := lastUser([]byte(`{"messages":[{"role":"user","content":"q"},{"role":"assistant","content":"","tool_calls":[{"id":"c1","function":{"name":"t"}}]},{"role":"tool","tool_call_id":"c1","content":"r1"}]}`))
	if text != "result:t r1" {
		t.Fatalf("%q", text)
	}
	text, _ = lastUser([]byte(`{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"u1","name":"n"}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"u1","content":[{"type":"text","text":"ok"}]},{"type":"text","text":"more"}]}]}`))
	if text != "result:n ok\nmore" {
		t.Fatalf("%q", text)
	}
}

// The fake counts like a provider when asked to: tokens by the size of the request, read from
// the cache where an earlier request sent the same bytes; it cuts a page at max_content_tokens,
// fails a web call beyond max_uses in one turn, and refuses a request beyond the window.
func TestMeterAndWebBounds(t *testing.T) {
	page := strings.Repeat("Seite ", 10000)
	s := New(Script{Meter: true, Rules: []Rule{{When: "", Reply: Reply{Text: "ok", Web: []Web{
		{Fetch: "https://a.example/1", Text: page}, {Fetch: "https://a.example/2", Text: page}, {Fetch: "https://a.example/3", Text: page}}}}}})
	ts := httptest.NewServer(s)
	defer ts.Close()
	ask := func(body string) (status int, usage map[string]float64, out string) {
		usage = map[string]float64{}
		resp, err := http.Post(ts.URL+"/anthropic/v1/messages", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		for _, line := range strings.Split(string(raw), "\n") {
			var ev struct {
				Type  string         `json:"type"`
				Usage map[string]any `json:"usage"`
			}
			if strings.HasPrefix(line, "data: ") && json.Unmarshal([]byte(line[6:]), &ev) == nil && ev.Type == "message_delta" {
				for k, v := range ev.Usage {
					if n, ok := v.(float64); ok {
						usage[k] = n
					}
				}
			}
		}
		return resp.StatusCode, usage, string(raw)
	}
	tools := `"tools":[{"type":"web_fetch_20260318","name":"web_fetch","max_uses":2,"max_content_tokens":1000}]`
	first := `{"messages":[{"role":"user","content":[{"type":"text","text":"` + strings.Repeat("lang ", 4000) + `"}]}`
	status, u, out := ask(first + `],` + tools + `}`)
	if status != 200 || u["cache_read_input_tokens"] != 0 || u["cache_creation_input_tokens"] < 4000 || u["input_tokens"] < 2000 {
		t.Fatalf("the first request: %d %v", status, u)
	}
	if n := strings.Count(out, "Seite "); n > 2*1000*4/6+2 || n < 1000 {
		t.Errorf("%d times the page's text in the answer", n)
	}
	if strings.Count(out, "max_uses_exceeded") != 1 {
		t.Error("the third page was read although max_uses is 2")
	}
	_, u, _ = ask(first + `,{"role":"assistant","content":[{"type":"text","text":"ok"}]},{"role":"user","content":[{"type":"text","text":"und?"}]}],` + tools + `}`)
	if u["cache_read_input_tokens"] < 4000 || u["cache_creation_input_tokens"] > 200 {
		t.Errorf("the second request: %v", u)
	}
	s.SetScript(Script{Window: 1000})
	if status, _, out := ask(first + `]}`); status != 400 || !strings.Contains(out, "prompt is too long") {
		t.Errorf("beyond the window: %d %s", status, out)
	}
}

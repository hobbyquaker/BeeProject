// Package fakellm is a scripted language-model server for the assistant's tests and the page's
// end-to-end tests: it speaks Anthropic's Messages API and OpenAI's chat completions, both
// streamed, and answers from a script of rules instead of a model. No test ever reaches a real
// provider.
//
// Mount the handler anywhere; a path ending in /v1/messages is Anthropic's, one ending in
// /chat/completions OpenAI's; /models lists the script's models (Anthropic's shape below a path
// with /anthropic/ in it, OpenAI's otherwise). Below the mount point, /fake/script (PUT, GET)
// replaces or shows the script, /fake/requests (GET, DELETE) shows or forgets the requests seen.
//
// A reply can play Anthropic's server-side web tools (Reply.Web): searches and page reads with
// their result blocks, citations and usage, as the real API streams them.
//
// A rule matches when its When text occurs in the newest user message: the person's text, or for
// the answers to tool calls one line per answer "result:<tool> <content>". An attached picture is the
// line "[image image/jpeg 800x600]", a PDF "[pdf <name>]", a text document its name and text. The first rule that
// matches answers; a rule with Times stops matching after that many answers. Without a match the
// answer is the text "(no rule matched)".
package fakellm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Script is what the server answers.
type Script struct {
	// Key, when set, must be sent (x-api-key or Authorization: Bearer); otherwise 401.
	Key   string `json:"key,omitempty"`
	Rules []Rule `json:"rules"`
	// Models are the models listed (default: one Claude and one other).
	Models []Model `json:"models,omitempty"`
	// Meter makes the usage of every answer follow the request, as a provider's does: a token
	// for every four bytes, read from the cache as far as an earlier request sent the same bytes
	// and written for the rest. A reply's own Usage still wins.
	Meter bool `json:"meter,omitempty"`
	// Window, when set, is the model's context window in tokens (counted like Meter): a longer
	// request is refused in Anthropic's words, "prompt is too long".
	Window int `json:"window,omitempty"`
}

// Model is a listed model.
type Model struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Context int    `json:"context,omitempty"`
	// PriceIn and PriceOut per token, as OpenRouter lists them (decimal strings).
	PriceIn  string `json:"price_in,omitempty"`
	PriceOut string `json:"price_out,omitempty"`
}

// Rule is one answer of the script.
type Rule struct {
	When  string `json:"when"`
	Times int    `json:"times,omitempty"`
	Reply Reply  `json:"reply"`
	used  int
}

// Call is a tool call the fake model makes.
type Call struct {
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// Web is one use of Anthropic's server-side web tools by the fake model: a search (Search is the
// query) or a page read (Fetch is the address). It is played only when the request declares the
// tool (web_search_… or web_fetch_… in tools), as the real API would; otherwise it is left out.
// The results carry an encrypted_content the next request must send back unchanged.
type Web struct {
	Search  string      `json:"search,omitempty"`
	Results []WebResult `json:"results,omitempty"`
	Fetch   string      `json:"fetch,omitempty"`
	Title   string      `json:"title,omitempty"`
	// Text is the fetched page's text.
	Text string `json:"text,omitempty"`
	// Error makes the call fail with this code (max_uses_exceeded, url_not_accessible …): a
	// result block with an error object, in an answer of status 200.
	Error string `json:"error,omitempty"`
}

// WebResult is a search result.
type WebResult struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// Usage is the usage reported.
type Usage struct {
	Input      int      `json:"input"`
	Output     int      `json:"output"`
	CacheRead  int      `json:"cache_read"`
	CacheWrite int      `json:"cache_write"`
	Cost       *float64 `json:"cost,omitempty"`
}

// Reply is how the fake model answers.
type Reply struct {
	Text  string `json:"text,omitempty"`
	Calls []Call `json:"calls,omitempty"`
	// Web are web searches and page reads before the text (Anthropic's format only); Cite makes
	// the text cite the search results.
	Web  []Web `json:"web,omitempty"`
	Cite bool  `json:"cite,omitempty"`
	// Thinking adds a thinking block (Anthropic; reasoning details with a signature in the chat
	// format) that is bound to the conversation it is produced in: the system prompt, the tools
	// and the messages before it. A later request that sends it back under anything else is
	// refused as Anthropic refuses it (binding.go).
	Thinking bool `json:"thinking,omitempty"`
	// Stop: "" (end, or tools when there are calls), "refusal", "max_tokens", "pause".
	Stop    string `json:"stop,omitempty"`
	Refusal string `json:"refusal,omitempty"`
	// Status answers with this HTTP error status and Error as the message (RetryAfter as the
	// header) instead of a stream.
	Status     int    `json:"status,omitempty"`
	Error      string `json:"error,omitempty"`
	RetryAfter string `json:"retry_after,omitempty"`
	// FailAfter sends a stream error after this many text pieces.
	FailAfter int `json:"fail_after,omitempty"`
	// Hang stops sending after the first piece and keeps the connection open until the client
	// goes away (stop and timeout tests).
	Hang bool `json:"hang,omitempty"`
	// Chunk is the size of a text piece in runes (default 6); DelayMS the pause between pieces.
	Chunk   int    `json:"chunk,omitempty"`
	DelayMS int    `json:"delay_ms,omitempty"`
	Usage   *Usage `json:"usage,omitempty"`
}

// Server is the fake.
type Server struct {
	mu       sync.Mutex
	script   Script
	requests []json.RawMessage
	sigs     map[string]bool
	n        int
	// sent are the bodies of the newest requests, for Meter's cache
	sent [][]byte
}

// New makes a server with a script.
func New(s Script) *Server {
	srv := &Server{sigs: map[string]bool{}}
	srv.SetScript(s)
	return srv
}

// SetScript replaces the script.
func (s *Server) SetScript(sc Script) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range sc.Rules {
		sc.Rules[i].used = 0
	}
	s.script = sc
}

// Requests answers the request bodies seen, oldest first.
func (s *Server) Requests() []json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]json.RawMessage(nil), s.requests...)
}

// Trust makes the server accept encrypted web results it did not give out itself: those of a
// conversation stored by an earlier server.
func (s *Server) Trust(encrypted ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range encrypted {
		s.sigs[e] = true
	}
}

// Reset forgets the requests.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case strings.HasSuffix(p, "/fake/script"):
		s.serveScript(w, r)
	case strings.HasSuffix(p, "/fake/requests"):
		if r.Method == http.MethodDelete {
			s.Reset()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, s.Requests())
	case strings.HasSuffix(p, "/models") && r.Method == http.MethodGet:
		if !s.authorised(r) {
			s.unauthorised(w, strings.Contains(p, "/anthropic/"))
			return
		}
		s.models(w, strings.Contains(p, "/anthropic/"))
	case strings.HasSuffix(p, "/v1/messages") && r.Method == http.MethodPost:
		s.messages(w, r, true)
	case strings.HasSuffix(p, "/chat/completions") && r.Method == http.MethodPost:
		s.messages(w, r, false)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) serveScript(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPut, http.MethodPost:
		var sc Script
		if err := json.NewDecoder(r.Body).Decode(&sc); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.SetScript(sc)
		w.WriteHeader(http.StatusNoContent)
	default:
		s.mu.Lock()
		sc := s.script
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, sc)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) authorised(r *http.Request) bool {
	s.mu.Lock()
	key := s.script.Key
	s.mu.Unlock()
	if key == "" {
		return true
	}
	return r.Header.Get("x-api-key") == key || r.Header.Get("Authorization") == "Bearer "+key
}

func (s *Server) unauthorised(w http.ResponseWriter, anthropic bool) {
	if anthropic {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"type": "error", "error": map[string]any{"type": "authentication_error", "message": "invalid x-api-key"}})
		return
	}
	writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{"message": "No auth credentials found", "code": 401}})
}

func (s *Server) models(w http.ResponseWriter, anthropic bool) {
	s.mu.Lock()
	ms := s.script.Models
	s.mu.Unlock()
	if len(ms) == 0 {
		ms = []Model{{ID: "claude-opus-5-5", Name: "Claude Opus 5.5", Context: 1000000, PriceIn: "0.000004", PriceOut: "0.00002"}, {ID: "fake-small", Name: "Fake small", Context: 32768}}
	}
	if anthropic {
		var data []map[string]any
		for _, m := range ms {
			data = append(data, map[string]any{"id": m.ID, "display_name": m.Name, "max_input_tokens": m.Context, "max_tokens": 128000, "type": "model", "created_at": "2026-01-01T00:00:00Z"})
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": data, "has_more": false, "first_id": ms[0].ID, "last_id": ms[len(ms)-1].ID})
		return
	}
	var data []map[string]any
	for _, m := range ms {
		d := map[string]any{"id": m.ID, "name": m.Name, "object": "model"}
		if m.Context > 0 {
			d["context_length"] = m.Context
		}
		if m.PriceIn != "" {
			d["pricing"] = map[string]any{"prompt": m.PriceIn, "completion": m.PriceOut}
		}
		data = append(data, d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

// sealed makes an encrypted_content the server knows again without remembering it: it holds a
// digest of itself, so a conversation survives a restart of the server the fake is mounted in,
// and anything else in its place - or a changed one - is still refused.
func sealed(id string) string {
	sum := sha256.Sum256([]byte("fakellm web result " + id))
	return id + "-" + hex.EncodeToString(sum[:6])
}

func isSealed(enc string) bool {
	i := strings.LastIndex(enc, "-")
	return i > 0 && sealed(enc[:i]) == enc
}

// webDeclared says which of Anthropic's web tools a request declares.
func webDeclared(body []byte) (search, fetch bool) {
	var req struct {
		Tools []struct {
			Type string `json:"type"`
		} `json:"tools"`
	}
	_ = json.Unmarshal(body, &req)
	for _, t := range req.Tools {
		search = search || strings.HasPrefix(t.Type, "web_search_")
		fetch = fetch || strings.HasPrefix(t.Type, "web_fetch_")
	}
	return search, fetch
}

// encrypted answers the encrypted_content of the search results and the encrypted_index of the
// citations a request sends back.
func encrypted(body []byte) []string {
	var req struct {
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(body, &req)
	var out []string
	for _, m := range req.Messages {
		if m.Role != "assistant" {
			continue
		}
		var blocks []struct {
			Type      string          `json:"type"`
			Content   json.RawMessage `json:"content"`
			Citations []struct {
				Type           string `json:"type"`
				EncryptedIndex string `json:"encrypted_index"`
			} `json:"citations"`
		}
		if json.Unmarshal(m.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			for _, c := range b.Citations {
				if c.Type == "web_search_result_location" {
					out = append(out, c.EncryptedIndex)
				}
			}
			if b.Type != "web_search_tool_result" {
				continue
			}
			var results []struct {
				EncryptedContent string `json:"encrypted_content"`
			}
			if json.Unmarshal(b.Content, &results) == nil {
				for _, r := range results {
					out = append(out, r.EncryptedContent)
				}
			}
		}
	}
	return out
}

// request is what the fake reads of a request, in both formats.
type request struct {
	Messages []struct {
		Role      string          `json:"role"`
		Content   json.RawMessage `json:"content"`
		ToolCalls []struct {
			ID       string `json:"id"`
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tool_calls"`
		ToolCallID string `json:"tool_call_id"`
	} `json:"messages"`
}

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	Title     string          `json:"title"`
	Source    json.RawMessage `json:"source"`
	ImageURL  json.RawMessage `json:"image_url"`
	File      json.RawMessage `json:"file"`
	Thinking  string          `json:"thinking"`
	Signature string          `json:"signature"`
}

// lastUser answers the text a rule is matched against, and the thinking signatures the request
// carries.
func lastUser(body []byte) (string, []string) {
	var req request
	_ = json.Unmarshal(body, &req)
	names := map[string]string{}
	var sigs []string
	for _, m := range req.Messages {
		for _, tc := range m.ToolCalls {
			names[tc.ID] = tc.Function.Name
		}
		var blocks []block
		if json.Unmarshal(m.Content, &blocks) == nil {
			for _, b := range blocks {
				if b.Type == "tool_use" {
					names[b.ID] = b.Name
				}
				if b.Type == "thinking" && m.Role == "assistant" {
					sigs = append(sigs, b.Signature)
				}
			}
		}
	}
	// the newest user turn: OpenAI's tool messages after the last assistant message, or the
	// last user message
	var lines []string
	for i := len(req.Messages) - 1; i >= 0; i-- {
		m := req.Messages[i]
		if m.Role == "tool" {
			lines = append([]string{"result:" + names[m.ToolCallID] + " " + contentText(m.Content)}, lines...)
			continue
		}
		if len(lines) > 0 {
			break
		}
		if m.Role != "user" {
			continue
		}
		var str string
		if json.Unmarshal(m.Content, &str) == nil {
			return str, sigs
		}
		var blocks []block
		_ = json.Unmarshal(m.Content, &blocks)
		shown := false
		for _, b := range blocks {
			switch b.Type {
			case "text":
				lines = append(lines, b.Text)
				shown = shown || strings.HasPrefix(b.Text, shownPrefix)
			case "tool_result":
				lines = append(lines, "result:"+names[b.ToolUseID]+" "+contentText(b.Content))
			default:
				lines = append(lines, seen(b))
			}
		}
		if shown {
			continue // the files belong to the tool answers before them
		}
		break
	}
	return strings.Join(lines, "\n"), sigs
}

func contentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []block
	_ = json.Unmarshal(raw, &blocks)
	var out []string
	for _, b := range blocks {
		if b.Type == "text" || b.Type == "" {
			out = append(out, b.Text)
		} else {
			out = append(out, seen(b))
		}
	}
	return strings.Join(out, "")
}

func (s *Server) pick(text string) Reply {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.script.Rules {
		r := &s.script.Rules[i]
		if r.Times > 0 && r.used >= r.Times {
			continue
		}
		if strings.Contains(text, r.When) {
			r.used++
			return r.Reply
		}
	}
	return Reply{Text: "(no rule matched)"}
}

func (s *Server) messages(w http.ResponseWriter, r *http.Request, anthropic bool) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	s.mu.Lock()
	s.requests = append(s.requests, json.RawMessage(body))
	if len(s.requests) > 200 {
		s.requests = s.requests[len(s.requests)-200:]
	}
	s.n++
	n := s.n
	s.mu.Unlock()
	if !s.authorised(r) {
		s.unauthorised(w, anthropic)
		return
	}
	text, _ := lastUser(body)
	// like the real API: a request of a wrong shape, or one whose thinking blocks do not belong
	// to the conversation it sends, is refused before anything is answered (binding.go)
	bind := bindChat(body)
	if anthropic {
		bind = bindAnthropic(body)
	}
	refusal := bind.problem
	if refusal == "" {
		refusal = badFile(body)
	}
	// what is counted and compared below has no use for a photo's megabytes
	body = light(body)
	if refusal == "" {
		refusal = bind.check()
	}
	if refusal != "" {
		if anthropic {
			writeJSON(w, http.StatusBadRequest, map[string]any{"type": "error", "error": map[string]any{"type": "invalid_request_error", "message": refusal}})
		} else {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"message": refusal, "code": 400}})
		}
		return
	}
	if anthropic {
		s.mu.Lock()
		for _, enc := range encrypted(body) {
			if !s.sigs[enc] && !isSealed(enc) {
				s.mu.Unlock()
				writeJSON(w, http.StatusBadRequest, map[string]any{"type": "error", "error": map[string]any{"type": "invalid_request_error", "message": "web search result: encrypted_content is missing or was modified"}})
				return
			}
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	meter, window := s.script.Meter, s.script.Window
	s.mu.Unlock()
	if window > 0 && len(body)/4 > window {
		msg := fmt.Sprintf("prompt is too long: %d tokens > %d maximum", len(body)/4, window)
		if anthropic {
			writeJSON(w, http.StatusBadRequest, map[string]any{"type": "error", "error": map[string]any{"type": "invalid_request_error", "message": msg}})
		} else {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"message": "This model's maximum context length is exceeded: " + msg, "code": 400}})
		}
		return
	}
	rep := s.pick(text)
	search, fetch := webDeclared(body)
	lim := webLimits(body)
	var web []Web
	searched, fetched := lim.searched, lim.fetched
	for _, wb := range rep.Web {
		switch {
		case wb.Fetch != "" && fetch && anthropic:
			// like the real tool: a page is cut at max_content_tokens, and a call beyond max_uses
			// in one turn fails
			fetched++
			if lim.fetches > 0 && fetched > lim.fetches {
				wb.Error = "max_uses_exceeded"
			}
			if lim.content > 0 && len(wb.Text) > lim.content*4 {
				wb.Text = wb.Text[:lim.content*4]
			}
			web = append(web, wb)
		case wb.Fetch == "" && search && anthropic:
			searched++
			if lim.searches > 0 && searched > lim.searches {
				wb.Error = "max_uses_exceeded"
			}
			web = append(web, wb)
		}
	}
	rep.Web = web
	if meter && rep.Usage == nil && rep.Status == 0 {
		rep.Usage = s.metered(body, rep)
	}
	if rep.Status != 0 {
		if rep.RetryAfter != "" {
			w.Header().Set("Retry-After", rep.RetryAfter)
		}
		msg := rep.Error
		if msg == "" {
			msg = http.StatusText(rep.Status)
		}
		if anthropic {
			writeJSON(w, rep.Status, map[string]any{"type": "error", "error": map[string]any{"type": "api_error", "message": msg}})
		} else {
			writeJSON(w, rep.Status, map[string]any{"error": map[string]any{"message": msg, "code": rep.Status}})
		}
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	st := &streamer{w: w, ctx: r, delay: time.Duration(rep.DelayMS) * time.Millisecond}
	if anthropic {
		s.anthropicStream(st, rep, n, bind.mint(n))
	} else {
		openAIStream(st, rep, n, bind.mint(n))
	}
}

// limits are the web tools' bounds a request declares, and how often the turn it continues has
// used each tool already.
type limits struct {
	searches, fetches, content int
	searched, fetched          int
}

func webLimits(body []byte) limits {
	var req struct {
		Tools []struct {
			Type    string `json:"type"`
			MaxUses int    `json:"max_uses"`
			Content int    `json:"max_content_tokens"`
		} `json:"tools"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(body, &req)
	var l limits
	for _, t := range req.Tools {
		switch {
		case strings.HasPrefix(t.Type, "web_search_"):
			l.searches = t.MaxUses
		case strings.HasPrefix(t.Type, "web_fetch_"):
			l.fetches, l.content = t.MaxUses, t.Content
		}
	}
	// a turn spans the requests since the person's last message: one whose last message holds
	// only tool results continues it
	for i := len(req.Messages) - 1; i >= 0; i-- {
		m := req.Messages[i]
		var blocks []block
		if json.Unmarshal(m.Content, &blocks) != nil {
			break
		}
		if m.Role == "user" {
			person := false
			for _, b := range blocks {
				person = person || b.Type != "tool_result"
			}
			if person {
				break
			}
			continue
		}
		for _, b := range blocks {
			if b.Type == "server_tool_use" && b.Name == "web_search" {
				l.searched++
			}
			if b.Type == "server_tool_use" && b.Name == "web_fetch" {
				l.fetched++
			}
		}
	}
	return l
}

// metered answers the usage of a request as a provider would count it (Script.Meter).
func (s *Server) metered(body []byte, rep Reply) *Usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	cached := 0
	for _, old := range s.sent {
		n := 0
		for n < len(old) && n < len(body) && old[n] == body[n] {
			n++
		}
		cached = max(cached, n)
	}
	if cached < 4096 {
		cached = 0 // a provider caches nothing that short
	}
	s.sent = append(s.sent, body)
	if len(s.sent) > 12 {
		s.sent = s.sent[len(s.sent)-12:]
	}
	// what the web tools return within the answer is read by the model in the same request
	in := 3
	for _, wb := range rep.Web {
		in += (len(wb.Text) + 400*len(wb.Results)) / 4
	}
	return &Usage{Input: in, Output: 40 + len(rep.Text)/4, CacheRead: cached / 4, CacheWrite: (len(body) - cached) / 4}
}

type streamer struct {
	w     http.ResponseWriter
	ctx   *http.Request
	delay time.Duration
}

func (st *streamer) event(name string, v any) {
	b, _ := json.Marshal(v)
	if name != "" {
		fmt.Fprintf(st.w, "event: %s\n", name)
	}
	fmt.Fprintf(st.w, "data: %s\n\n", b)
	st.flush()
	if st.delay > 0 {
		select {
		case <-time.After(st.delay):
		case <-st.ctx.Context().Done():
		}
	}
}

// flush sends what was written. Through the controller, not a type assertion on http.Flusher: mounted
// in the server, the writer is the request log's, which only unwraps to one that can flush.
func (st *streamer) flush() {
	http.NewResponseController(st.w).Flush() //nolint:errcheck // a client that went away ends the stream
}

func (st *streamer) hang() { <-st.ctx.Context().Done() }

func pieces(text string, n int) []string {
	if n <= 0 {
		n = 6
	}
	rs := []rune(text)
	var out []string
	for len(rs) > 0 {
		k := n
		if k > len(rs) {
			k = len(rs)
		}
		out = append(out, string(rs[:k]))
		rs = rs[k:]
	}
	return out
}

func usageOf(rep Reply) Usage {
	if rep.Usage != nil {
		return *rep.Usage
	}
	return Usage{Input: 1200, Output: 40 + len(rep.Text)/4, CacheRead: 6000, CacheWrite: 0}
}

func (s *Server) anthropicStream(st *streamer, rep Reply, n int, sig string) {
	u := usageOf(rep)
	st.event("message_start", map[string]any{"type": "message_start", "message": map[string]any{
		"id": fmt.Sprintf("msg_fake_%d", n), "type": "message", "role": "assistant", "model": "fake", "content": []any{},
		"stop_reason": nil, "usage": map[string]any{"input_tokens": u.Input, "output_tokens": 1, "cache_read_input_tokens": u.CacheRead, "cache_creation_input_tokens": u.CacheWrite},
	}})
	idx := 0
	if rep.Thinking {
		st.event("content_block_start", map[string]any{"type": "content_block_start", "index": idx, "content_block": map[string]any{"type": "thinking", "thinking": "", "signature": ""}})
		st.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": idx, "delta": map[string]any{"type": "signature_delta", "signature": sig}})
		st.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": idx})
		idx++
	}
	searches, fetches := 0, 0
	var cites []any
	for i, wb := range rep.Web {
		id := fmt.Sprintf("srvtoolu_%d_%d", n, i)
		name, in := "web_search", map[string]any{"query": wb.Search}
		if wb.Fetch != "" {
			name, in = "web_fetch", map[string]any{"url": wb.Fetch}
		}
		raw, _ := json.Marshal(in)
		st.event("content_block_start", map[string]any{"type": "content_block_start", "index": idx, "content_block": map[string]any{"type": "server_tool_use", "id": id, "name": name, "input": map[string]any{}, "caller": map[string]any{"type": "direct"}}})
		for _, p := range pieces(string(raw), 9) {
			st.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": idx, "delta": map[string]any{"type": "input_json_delta", "partial_json": p}})
		}
		st.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": idx})
		idx++
		var result map[string]any
		switch {
		case wb.Fetch != "" && wb.Error != "":
			fetches++
			result = map[string]any{"type": "web_fetch_tool_result", "tool_use_id": id, "content": map[string]any{"type": "web_fetch_tool_result_error", "error_code": wb.Error}}
		case wb.Fetch != "":
			fetches++
			result = map[string]any{"type": "web_fetch_tool_result", "tool_use_id": id, "content": map[string]any{"type": "web_fetch_result", "url": wb.Fetch, "retrieved_at": "2026-12-23T10:00:00Z",
				"content": map[string]any{"type": "document", "title": wb.Title, "citations": map[string]any{"enabled": true}, "source": map[string]any{"type": "text", "media_type": "text/plain", "data": wb.Text}}}}
		case wb.Error != "":
			result = map[string]any{"type": "web_search_tool_result", "tool_use_id": id, "content": map[string]any{"type": "web_search_tool_result_error", "error_code": wb.Error}}
		default:
			searches++
			results := []any{}
			for j, r := range wb.Results {
				enc := sealed(fmt.Sprintf("enc-%d-%d-%d", n, i, j))
				results = append(results, map[string]any{"type": "web_search_result", "url": r.URL, "title": r.Title, "encrypted_content": enc, "page_age": "December 1, 2026"})
				cites = append(cites, map[string]any{"type": "web_search_result_location", "url": r.URL, "title": r.Title, "encrypted_index": enc, "cited_text": "…"})
			}
			result = map[string]any{"type": "web_search_tool_result", "tool_use_id": id, "content": results}
		}
		result["caller"] = map[string]any{"type": "direct"}
		st.event("content_block_start", map[string]any{"type": "content_block_start", "index": idx, "content_block": result})
		st.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": idx})
		idx++
	}
	if rep.Text != "" {
		st.event("content_block_start", map[string]any{"type": "content_block_start", "index": idx, "content_block": map[string]any{"type": "text", "text": ""}})
		if rep.Cite {
			for _, c := range cites {
				st.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": idx, "delta": map[string]any{"type": "citations_delta", "citation": c}})
			}
		}
		for i, p := range pieces(rep.Text, rep.Chunk) {
			if rep.FailAfter > 0 && i == rep.FailAfter {
				st.event("error", map[string]any{"type": "error", "error": map[string]any{"type": "overloaded_error", "message": "Overloaded"}})
				return
			}
			st.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": idx, "delta": map[string]any{"type": "text_delta", "text": p}})
			if rep.Hang {
				st.hang()
				return
			}
		}
		st.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": idx})
		idx++
	} else if rep.Hang {
		st.hang()
		return
	}
	for i, c := range rep.Calls {
		in := string(c.Input)
		if in == "" {
			in = "{}"
		}
		st.event("content_block_start", map[string]any{"type": "content_block_start", "index": idx, "content_block": map[string]any{"type": "tool_use", "id": fmt.Sprintf("toolu_%d_%d", n, i), "name": c.Name, "input": map[string]any{}}})
		// the input split across pieces, as the real stream does
		for _, p := range pieces(in, 7) {
			st.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": idx, "delta": map[string]any{"type": "input_json_delta", "partial_json": p}})
		}
		st.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": idx})
		idx++
	}
	stop := "end_turn"
	var details any
	switch {
	case rep.Stop == "refusal":
		stop = "refusal"
		details = map[string]any{"type": "refusal", "category": nil, "explanation": rep.Refusal}
	case rep.Stop == "max_tokens":
		stop = "max_tokens"
	case rep.Stop == "pause":
		stop = "pause_turn"
	case len(rep.Calls) > 0:
		stop = "tool_use"
	}
	st.event("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": stop, "stop_sequence": nil, "stop_details": details}, "usage": map[string]any{"output_tokens": u.Output, "input_tokens": u.Input, "cache_read_input_tokens": u.CacheRead, "cache_creation_input_tokens": u.CacheWrite,
		"server_tool_use": map[string]any{"web_search_requests": searches, "web_fetch_requests": fetches}}})
	st.event("message_stop", map[string]any{"type": "message_stop"})
}

func openAIStream(st *streamer, rep Reply, n int, sig string) {
	id := fmt.Sprintf("chatcmpl-fake-%d", n)
	chunk := func(delta map[string]any, finish any) map[string]any {
		return map[string]any{"id": id, "object": "chat.completion.chunk", "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
	}
	st.event("", chunk(map[string]any{"role": "assistant", "content": ""}, nil))
	if rep.Thinking {
		st.event("", chunk(map[string]any{"reasoning": "…", "reasoning_details": []any{map[string]any{"type": "reasoning.text", "text": "…", "signature": sig, "index": 0}}}, nil))
	}
	for i, p := range pieces(rep.Text, rep.Chunk) {
		if rep.FailAfter > 0 && i == rep.FailAfter {
			st.event("", map[string]any{"error": map[string]any{"message": "upstream failed", "code": 502}})
			return
		}
		st.event("", chunk(map[string]any{"content": p}, nil))
		if rep.Hang {
			st.hang()
			return
		}
	}
	if rep.Text == "" && rep.Hang {
		st.hang()
		return
	}
	for i, c := range rep.Calls {
		in := string(c.Input)
		if in == "" {
			in = "{}"
		}
		for j, p := range pieces(in, 7) {
			tc := map[string]any{"index": i, "function": map[string]any{"arguments": p}}
			if j == 0 {
				tc["id"] = fmt.Sprintf("call_%d_%d", n, i)
				tc["type"] = "function"
				tc["function"] = map[string]any{"name": c.Name, "arguments": p}
			}
			st.event("", chunk(map[string]any{"tool_calls": []any{tc}}, nil))
		}
	}
	finish := "stop"
	switch {
	case rep.Stop == "refusal":
		finish = "content_filter"
	case rep.Stop == "max_tokens":
		finish = "length"
	case len(rep.Calls) > 0:
		finish = "tool_calls"
	}
	st.event("", chunk(map[string]any{}, finish))
	u := usageOf(rep)
	usage := map[string]any{"prompt_tokens": u.Input + u.CacheRead + u.CacheWrite, "completion_tokens": u.Output, "total_tokens": u.Input + u.CacheRead + u.CacheWrite + u.Output, "prompt_tokens_details": map[string]any{"cached_tokens": u.CacheRead, "cache_write_tokens": u.CacheWrite}}
	if u.Cost != nil {
		usage["cost"] = *u.Cost
	}
	st.event("", map[string]any{"id": id, "object": "chat.completion.chunk", "choices": []any{}, "usage": usage})
	fmt.Fprint(st.w, "data: [DONE]\n\n")
	st.flush()
}

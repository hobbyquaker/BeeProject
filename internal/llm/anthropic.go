package llm

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"
)

// The Anthropic adapter: the Messages API through Anthropic's own Go SDK (decided 2026-12-10,
// whatever its size: the wire format moves, and hand-rolled ones broke in she). The request is
// built for current Claude models: no sampling parameters, no forced tool choice, thinking left
// to the model (adaptive; it cannot be switched off on Opus 5.5 and later) and its depth set through the
// effort, sent explicitly. Thinking blocks come back in the answer and are replayed unchanged.
// With Config.Web the provider's own web_search and web_fetch tools are declared beside ours
// (web.go); they run at the provider, inside the same request.
// Caching: one breakpoint after the static system block (the tools and the static prompt: the
// same bytes for every conversation under the same settings) and the automatic one at the end of
// the conversation. Both rest on the prefix never changing while a transcript lives.

type anthropicProvider struct {
	c      Config
	client anthropic.Client
}

func newAnthropic(c Config) *anthropicProvider {
	opts := []option.RequestOption{
		option.WithAPIKey(c.Key),
		option.WithBaseURL(strings.TrimRight(c.BaseURL, "/") + "/"),
		option.WithHTTPClient(c.HTTP),
		// one retry on a connection failure, 429 or 529 before anything was streamed (the SDK
		// honours retry-after)
		option.WithMaxRetries(1),
	}
	if c.UserAgent != "" {
		opts = append(opts, option.WithHeader("User-Agent", c.UserAgent))
	}
	return &anthropicProvider{c: c, client: anthropic.NewClient(opts...)}
}

func (p *anthropicProvider) Models(ctx context.Context) ([]Model, error) {
	var out []Model
	it := p.client.Models.ListAutoPaging(ctx, anthropic.ModelListParams{})
	for it.Next() {
		m := it.Current()
		out = append(out, Model{ID: m.ID, Name: m.DisplayName, Context: int(m.MaxInputTokens)})
		if len(out) >= 500 {
			break
		}
	}
	if err := it.Err(); err != nil {
		return nil, p.err(err, false)
	}
	return out, nil
}

// effortModel matches the Claude models that take an effort: Opus 4.5 and later, and every model
// of the generations from 5 on.
var effortModel = regexp.MustCompile(`^claude-((opus-4-[5-9])|((opus|sonnet|haiku|fable|mythos)-([5-9]|[1-9][0-9])))`)

// supportsEffort says whether a model takes output_config.effort.
func supportsEffort(model string) bool { return effortModel.MatchString(model) }

func (p *anthropicProvider) NewSession(sys System, tools []Tool) Session {
	s := &anthropicSession{p: p}
	// The prefix is rendered here, once, and kept as the bytes that are sent (transcript.go).
	system := []anthropic.TextBlockParam{{Text: sys.Static, CacheControl: anthropic.NewCacheControlEphemeralParam()}}
	if sys.Dynamic != "" {
		system = append(system, anthropic.TextBlockParam{Text: sys.Dynamic})
	}
	for _, b := range system {
		s.system = append(s.system, mustJSON(b))
	}
	// sorted, so the same tools render the same bytes in every conversation (the cache's prefix)
	ts := append([]Tool(nil), tools...)
	sort.Slice(ts, func(i, j int) bool { return ts[i].Name < ts[j].Name })
	for _, t := range ts {
		tp := anthropic.ToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			InputSchema: schemaParam(t.Schema),
		}
		s.tools = append(s.tools, mustJSON(anthropic.ToolUnionParam{OfTool: &tp}))
	}
	// the provider's web tools after ours, always in the same order
	for _, t := range anthropicWebTools(p.c.Web) {
		s.tools = append(s.tools, mustJSON(t))
	}
	return s
}

// mustJSON renders a value of the SDK's request types.
func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic("llm: a request part cannot be rendered: " + err.Error())
	}
	return b
}

// schemaParam turns a JSON schema into the SDK's input schema.
func schemaParam(schema map[string]any) anthropic.ToolInputSchemaParam {
	sp := anthropic.ToolInputSchemaParam{Properties: schema["properties"], ExtraFields: map[string]any{}}
	if req, ok := schema["required"].([]string); ok {
		sp.Required = req
	}
	for k, v := range schema {
		if k != "properties" && k != "required" && k != "type" {
			sp.ExtraFields[k] = v
		}
	}
	return sp
}

type anthropicSession struct {
	p *anthropicProvider
	// system and tools are the session's prefix as it is sent, fixed when the session was made
	system   []json.RawMessage
	tools    []json.RawMessage
	messages []json.RawMessage
	size     int
}

func (s *anthropicSession) add(m anthropic.MessageParam) []byte {
	b := mustJSON(m)
	s.size += len(b)
	s.messages = append(s.messages, b)
	return b
}

// fileBlock is an attached file as a content block, with a mark for its content.
func fileBlock(f File) anthropic.ContentBlockParamUnion {
	switch f.Kind {
	case FileImage:
		return anthropic.NewImageBlockBase64(f.MediaType, f.mark())
	case FilePDF:
		b := anthropic.NewDocumentBlock(anthropic.Base64PDFSourceParam{Data: f.mark()})
		b.OfDocument.Title = anthropic.String(f.title())
		return b
	}
	b := anthropic.NewDocumentBlock(anthropic.PlainTextSourceParam{Data: f.mark()})
	b.OfDocument.Title = anthropic.String(f.title())
	return b
}

func (s *anthropicSession) User(text string, files ...File) {
	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(files)+1)
	for _, f := range files {
		blocks = append(blocks, fileBlock(f))
	}
	s.add(anthropic.NewUserMessage(append(blocks, anthropic.NewTextBlock(text))...))
}

func (s *anthropicSession) Results(rs []ToolResult) {
	if len(rs) == 0 {
		return
	}
	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(rs))
	for _, r := range rs {
		b := anthropic.NewToolResultBlock(r.ID, r.Content, r.IsError)
		for _, f := range r.Files {
			u := fileBlock(f)
			b.OfToolResult.Content = append(b.OfToolResult.Content, anthropic.ToolResultBlockParamContentUnion{OfImage: u.OfImage, OfDocument: u.OfDocument})
		}
		blocks = append(blocks, b)
	}
	s.add(anthropic.NewUserMessage(blocks...))
}

func (s *anthropicSession) Size() int { return s.size }

// params is the next request; size is the length of its messages with the attached files in them.
func (s *anthropicSession) params() (params anthropic.MessageNewParams, size int, err error) {
	c := s.p.c
	full, size, err := withAllFiles(s.messages, c.Load)
	if err != nil {
		return params, 0, err
	}
	// the stored bytes are what is sent: nothing is parsed into fields and written again
	messages := make([]anthropic.MessageParam, len(full))
	for i, raw := range full {
		messages[i] = param.Override[anthropic.MessageParam](raw)
	}
	system := make([]anthropic.TextBlockParam, len(s.system))
	for i, raw := range s.system {
		system[i] = param.Override[anthropic.TextBlockParam](raw)
	}
	tools := make([]anthropic.ToolUnionParam, len(s.tools))
	for i, raw := range s.tools {
		tools[i] = param.Override[anthropic.ToolUnionParam](raw)
	}
	params = anthropic.MessageNewParams{
		Model:        anthropic.Model(c.Model),
		MaxTokens:    int64(c.MaxTokens),
		System:       system,
		Tools:        tools,
		Messages:     messages,
		CacheControl: anthropic.NewCacheControlEphemeralParam(),
	}
	if supportsEffort(c.Model) {
		effort := c.Effort
		if effort == "" {
			effort = DefaultEffort
		}
		params.OutputConfig = anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(effort)}
	}
	return params, size, nil
}

func (s *anthropicSession) Step(ctx context.Context, emit func(Delta)) (Step, error) {
	params, size, err := s.params()
	if err != nil {
		return Step{}, err
	}
	ctx, guard := idleGuard(ctx, IdleTimeout, sendTime(size))
	defer guard.stop()
	stream := s.p.client.Messages.NewStreaming(ctx, params)
	defer stream.Close()
	msg := anthropic.Message{}
	streamed := false
	web := map[int64]bool{} // the content blocks that are web calls being written
	for stream.Next() {
		guard.kick()
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return Step{}, &Error{Code: CodeProvider, Msg: "the provider's answer could not be read: " + err.Error(), Streamed: true}
		}
		streamed = true
		if emit == nil {
			continue
		}
		switch e := ev.AsAny().(type) {
		case anthropic.ContentBlockStartEvent:
			switch e.ContentBlock.Type {
			case "thinking", "redacted_thinking":
				emit(Delta{Thinking: true})
			case "tool_use":
				emit(Delta{Tool: e.ContentBlock.Name})
			case "server_tool_use":
				web[e.Index] = webKind(e.ContentBlock.Name) != ""
			case "web_search_tool_result", "web_fetch_tool_result":
				// the result comes whole with the block's start
				var b webBlock
				if json.Unmarshal([]byte(e.ContentBlock.RawJSON()), &b) == nil {
					if c, ok := b.finish(WebCall{}); ok {
						emit(Delta{Web: &c})
					}
				}
			}
		case anthropic.ContentBlockStopEvent:
			// the query or the address is complete: the search starts now
			if web[e.Index] && int(e.Index) < len(msg.Content) {
				blk := msg.Content[e.Index]
				in, _ := json.Marshal(blk.Input)
				if c, ok := (webBlock{Type: "server_tool_use", ID: blk.ID, Name: blk.Name, Input: in}).start(); ok {
					emit(Delta{Web: &c})
				}
			}
		case anthropic.ContentBlockDeltaEvent:
			if t, ok := e.Delta.AsAny().(anthropic.TextDelta); ok && t.Text != "" {
				emit(Delta{Text: t.Text})
			}
		}
	}
	if err := stream.Err(); err != nil {
		if guard.fired() {
			return Step{}, &Error{Code: CodeTimeout, Msg: "the provider stopped answering", Streamed: streamed}
		}
		return Step{}, s.p.err(err, streamed)
	}
	step := Step{Usage: Usage{
		Input:       int(msg.Usage.InputTokens),
		Output:      int(msg.Usage.OutputTokens),
		CacheRead:   int(msg.Usage.CacheReadInputTokens),
		CacheWrite:  int(msg.Usage.CacheCreationInputTokens),
		WebSearches: int(msg.Usage.ServerToolUse.WebSearchRequests),
		WebFetches:  int(msg.Usage.ServerToolUse.WebFetchRequests),
	}}
	var text []string
	for _, b := range msg.Content {
		switch v := b.AsAny().(type) {
		case anthropic.TextBlock:
			text = append(text, v.Text)
		case anthropic.ToolUseBlock:
			in := json.RawMessage(v.JSON.Input.Raw())
			if len(in) == 0 {
				in = json.RawMessage("{}")
			}
			step.Calls = append(step.Calls, ToolCall{ID: v.ID, Name: v.Name, Input: in})
		}
	}
	step.Text = strings.Join(text, "")
	switch msg.StopReason {
	case anthropic.StopReasonToolUse:
		step.Stop = StopTools
	case anthropic.StopReasonMaxTokens:
		step.Stop = StopMaxTokens
	case anthropic.StopReasonRefusal:
		step.Stop = StopRefusal
		step.Refusal = msg.StopDetails.Explanation
	case anthropic.StopReasonPauseTurn:
		step.Stop = StopPause
	default:
		step.Stop = StopEnd
	}
	if len(step.Calls) > 0 && step.Stop == StopEnd {
		step.Stop = StopTools
	}
	if step.Stop == StopEnd && step.Text == "" && len(msg.Content) == 0 {
		return step, &Error{Code: CodeEmpty, Msg: "the model answered nothing"}
	}
	// verbatim: the answer goes back exactly as it came, thinking blocks, web calls and their
	// results and all
	stored := s.add(msg.ToParam())
	step.Web, step.Sources = webOf(stored)
	return step, nil
}

// err turns the SDK's error into an Error.
func (p *anthropicProvider) err(err error, streamed bool) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		msg := Redact(apiMessage(apiErr), p.c.Key)
		return &Error{Code: codeOfStatus(apiErr.StatusCode), Status: apiErr.StatusCode, Msg: msg, Streamed: streamed}
	}
	e := netError(err)
	e.Msg = Redact(e.Msg, p.c.Key)
	e.Streamed = streamed
	return e
}

// apiMessage is the provider's own message of an error answer, without the request line the
// SDK puts before it.
func apiMessage(e *anthropic.Error) string {
	var body struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(e.RawJSON()), &body) == nil && body.Error.Message != "" {
		return body.Error.Message
	}
	return e.Error()
}

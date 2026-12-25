// Package llm is the assistant's provider layer: one small interface over the language models a
// user can set up - Anthropic's Messages API (through Anthropic's own Go SDK) and every server
// that speaks the OpenAI chat-completions format (OpenAI, OpenRouter, Ollama, LM Studio, vLLM and hosted
// ones). It knows nothing of BeeProject: a session takes a system prompt and tools, and steps through a
// conversation, streaming what the model writes.
//
// A session keeps the provider's own message list, verbatim and append-only: what a model
// answered is sent back exactly as it came (current Claude models bind their thinking to the
// turn and refuse an edited history), and nothing is trimmed or rewritten. A conversation that
// grows too long goes on in a new session (the caller's business).
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Kinds of provider.
const (
	KindAnthropic = "anthropic"
	// KindOpenAI is OpenAI itself: the chat-completions adapter with OpenAI's address and the
	// parameters its current models take (max_completion_tokens, reasoning_effort).
	KindOpenAI     = "openai"
	KindOpenRouter = "openrouter"
	// KindCompatible is any server that speaks OpenAI's chat completions: Ollama, LM Studio,
	// vLLM and hosted ones. It needs an address.
	KindCompatible = "openai-compatible"
)

// Config is one provider as the session needs it.
type Config struct {
	Kind    string
	BaseURL string
	Key     string
	Model   string
	// Effort is low…max (Anthropic, and Anthropic models through OpenRouter); "" is the default.
	Effort string
	// MaxTokens bounds one answer (thinking counts against it); 0: 32000.
	MaxTokens int
	// UserAgent is sent with every request.
	UserAgent string
	// Web switches the provider's own web tools on (nil: off). Ignored by a kind that has none
	// (WebSupported).
	Web *WebTools
	// Pictures says the model can look at pictures, for the kinds where that depends on the model
	// (PicturesAsked).
	Pictures bool
	// Load answers the content of an attached file by its id, known false for an id that is none:
	// the same bytes every time (files.go). nil: no files.
	Load func(id string) (data []byte, known bool, err error)
	// HTTP replaces the client (tests); nil: a client with the package's timeouts.
	HTTP *http.Client
}

// Tool is a function the model may call.
type Tool struct {
	Name        string
	Description string
	// Schema is the JSON schema of the input: an object with properties.
	Schema map[string]any
}

// System is the system prompt: Static is the same for every conversation (cached at the
// provider), Dynamic is this conversation's (the installation, the user's instructions).
type System struct {
	Static  string
	Dynamic string
}

// ToolCall is a call the model asked for.
type ToolCall struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// ToolResult answers a call.
type ToolResult struct {
	ID      string
	Content string
	IsError bool
	// Files are attached files the answer shows the model.
	Files []File
}

// Stop says why an answer ended.
type Stop string

// The reasons.
const (
	StopEnd       Stop = "end"
	StopTools     Stop = "tools"
	StopMaxTokens Stop = "max-tokens"
	StopRefusal   Stop = "refusal"
	// StopPause: the provider paused a long turn (Anthropic, with its web tools): call Step
	// again, with nothing appended in between, and the turn goes on.
	StopPause Stop = "pause"
)

// Usage is what one answer cost in tokens, and in money where the provider says (OpenRouter).
type Usage struct {
	Input      int `json:"input"`
	Output     int `json:"output"`
	CacheRead  int `json:"cache_read"`
	CacheWrite int `json:"cache_write"`
	// Cost in US dollars as the provider reported it; nil when it did not.
	Cost *float64 `json:"cost,omitempty"`
	// WebSearches and WebFetches are the web requests the provider ran for the answer. A search
	// is billed apart from the tokens; a page read costs its tokens.
	WebSearches int `json:"web_searches,omitempty"`
	WebFetches  int `json:"web_fetches,omitempty"`
}

// Add sums two usages; a cost is summed only while both have one.
func (u Usage) Add(o Usage) Usage {
	r := Usage{Input: u.Input + o.Input, Output: u.Output + o.Output, CacheRead: u.CacheRead + o.CacheRead, CacheWrite: u.CacheWrite + o.CacheWrite,
		WebSearches: u.WebSearches + o.WebSearches, WebFetches: u.WebFetches + o.WebFetches}
	if u.Cost != nil && o.Cost != nil {
		c := *u.Cost + *o.Cost
		r.Cost = &c
	}
	return r
}

// Tokens is every token of the usage.
func (u Usage) Tokens() int { return u.Input + u.Output + u.CacheRead + u.CacheWrite }

// Step is one answer of the model.
type Step struct {
	// Text is the answer's text, every text block joined.
	Text  string
	Calls []ToolCall
	Stop  Stop
	Usage Usage
	// Refusal is the provider's explanation when Stop is StopRefusal.
	Refusal string
	// Web are the provider's web searches and page reads of this answer, in order; Sources the
	// pages the answer cites or read. The text of the pages stays in the transcript and is
	// never returned: it is untrusted, and only the model reads it.
	Web     []WebCall
	Sources []WebSource
}

// Delta is a piece of the answer while it streams.
type Delta struct {
	Text string
	// Thinking says the model is thinking (no text: the reasoning is not shown).
	Thinking bool
	// Tool names a call that is being written.
	Tool string
	// Web is a web search or page read of the provider: once when it starts (the query or the
	// address is known), once when its result is there (Done).
	Web *WebCall
}

// Session is one conversation with a provider.
type Session interface {
	// User appends the person's message, with the files attached to it before the text.
	User(text string, files ...File)
	// Results appends the answers to the calls of the last step (all of them in one message).
	Results(rs []ToolResult)
	// Step sends the conversation and appends the answer, verbatim; emit gets the pieces as they
	// stream. On an error nothing is appended.
	Step(ctx context.Context, emit func(Delta)) (Step, error)
	// Size is the transcript's length in bytes (what the next request carries besides the
	// system prompt, the tools and the content of attached files).
	Size() int
	// Transcript is the conversation so far in a form Provider.Resume takes: the provider's own
	// messages, byte for byte (thinking blocks and their signatures included), to be stored and
	// never edited. It is valid between steps; take it after Results, or after a Step that
	// asked for no tools.
	Transcript() ([]byte, error)
}

// Model is a model a provider offers.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Context is the model's window in tokens (0: unknown).
	Context int `json:"context,omitempty"`
	// Price per million tokens in US dollars where the provider's list says (OpenRouter).
	PriceIn  *float64 `json:"price_in,omitempty"`
	PriceOut *float64 `json:"price_out,omitempty"`
}

// Provider is a configured provider.
type Provider interface {
	NewSession(sys System, tools []Tool) Session
	// Resume makes a session that goes on where a stored transcript ends (after a restart, a
	// deploy, a change of the model): with the system prompt and the tools the transcript was
	// made with, byte for byte, not with today's. A transcript of another wire format
	// (Anthropic's against a chat-completions provider or the other way round) is refused with
	// ErrTranscript: the conversation then starts anew. One stored without its prefix is
	// refused with ErrPrefix: Redeclare takes it.
	Resume(transcript []byte) (Session, error)
	// Redeclare makes a session with a new system prompt and new tools that carries a stored
	// transcript's messages, without the model's reasoning (StripThinking): thinking blocks
	// belong to the prefix they were produced under and would be refused under another. For the
	// rare moments the prefix has to change under a conversation that should keep what it read.
	Redeclare(sys System, tools []Tool, transcript []byte) (Session, error)
	Models(ctx context.Context) ([]Model, error)
}

// New makes the provider of a configuration.
func New(c Config) (Provider, error) {
	if err := CheckBase(c.Kind, c.BaseURL, c.Key != ""); err != nil {
		return nil, err
	}
	if c.BaseURL == "" {
		c.BaseURL = DefaultBase(c.Kind)
	}
	if c.Model == "" {
		c.Model = DefaultModel(c.Kind)
	}
	if c.MaxTokens <= 0 {
		c.MaxTokens = 32000
	}
	if c.HTTP == nil {
		c.HTTP = NewHTTPClient()
	}
	switch c.Kind {
	case KindAnthropic:
		return newAnthropic(c), nil
	case KindOpenAI, KindOpenRouter, KindCompatible:
		return newOpenAI(c), nil
	}
	return nil, &Error{Code: CodeConfig, Msg: fmt.Sprintf("unknown kind of provider %q", c.Kind)}
}

// Error codes: what went wrong, for the page to say in plain words.
const (
	CodeConfig   = "config"   // the settings cannot work (no model, a bad address)
	CodeNetwork  = "network"  // no connection: DNS, refused, a timeout, TLS
	CodeAuth     = "auth"     // the key was refused (401/403)
	CodeRate     = "rate"     // too many requests or overloaded (429/529), after the retry
	CodeModel    = "model"    // the model is unknown or cannot do this (404, no tool support)
	CodeRequest  = "request"  // the provider refused the request (400, 413)
	CodeProvider = "provider" // the provider failed (5xx) or answered something unreadable
	CodeClock    = "clock"    // the certificate is not valid at the system's time
	CodeStopped  = "stopped"  // the turn was stopped
	CodeTimeout  = "timeout"  // the provider stopped answering
	CodeEmpty    = "empty"    // the model answered nothing
	CodeBudget   = "budget"   // a limit of the settings was reached
	CodeRedirect = "redirect" // the provider sent the request to another host
	CodeNoTools  = "no-tools" // the model does not support tools
	CodeRefusal  = "refusal"  // the model declined to answer
)

// ThinkingRefused says a provider refused a request because of the reasoning it carries: a
// thinking block that does not belong to the conversation it is sent with (Anthropic: "Invalid
// signature in thinking block. The block is bound to a different conversation"), directly or
// passed on by a router. The same conversation without its reasoning is accepted
// (StripThinking).
func ThinkingRefused(err error) bool {
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeRequest {
		return false
	}
	m := strings.ToLower(e.Msg)
	return strings.Contains(m, "thinking") && (strings.Contains(m, "signature") || strings.Contains(m, "different conversation")) ||
		strings.Contains(m, "prefix_mismatch_behavior")
}

// TooLong says a provider refused a request because it holds more than the model's context
// window takes (Anthropic: "prompt is too long"; chat-completions servers: "maximum context
// length", "context_length_exceeded" and the like). The conversation can go on with less.
func TooLong(err error) bool {
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeRequest {
		return false
	}
	m := strings.ToLower(e.Msg)
	for _, s := range []string{"prompt is too long", "context length", "context_length", "context window", "too many tokens", "maximum context", "input is too long"} {
		if strings.Contains(m, s) {
			return true
		}
	}
	return false
}

// Error is a provider's failure with a code.
type Error struct {
	Code string
	// Status is the HTTP status (0: none).
	Status int
	Msg    string
	// Streamed says part of the answer had arrived (no retry then).
	Streamed bool
}

func (e *Error) Error() string { return e.Msg }

// CodeOf answers an error's code ("" for nil, provider for an error of another kind).
func CodeOf(err error) string {
	if err == nil {
		return ""
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	if errors.Is(err, context.Canceled) {
		return CodeStopped
	}
	return CodeProvider
}

// codeOfStatus maps an HTTP status to a code.
func codeOfStatus(status int) string {
	switch {
	case status == 401 || status == 403:
		return CodeAuth
	case status == 429 || status == 529 || status == 503:
		return CodeRate
	case status == 404:
		return CodeModel
	case status >= 400 && status < 500:
		return CodeRequest
	}
	return CodeProvider
}

// netError turns a transport error into an Error.
func netError(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	if errors.Is(err, context.Canceled) {
		return &Error{Code: CodeStopped, Msg: "stopped"}
	}
	msg := err.Error()
	switch {
	case errors.Is(err, errRedirect):
		return &Error{Code: CodeRedirect, Msg: "the provider redirected the request to another host; it was not followed"}
	case strings.Contains(msg, "certificate has expired or is not yet valid"):
		return &Error{Code: CodeClock, Msg: "the provider's certificate is not valid at the system's time: is the system's clock right? (" + msg + ")"}
	case errors.Is(err, context.DeadlineExceeded) || isTimeout(err):
		return &Error{Code: CodeTimeout, Msg: "the provider did not answer in time"}
	}
	return &Error{Code: CodeNetwork, Msg: msg}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// The timeouts: connecting, the first byte of an answer, the silence between two pieces of a
// stream (local models think long).
var (
	ConnectTimeout   = 10 * time.Second
	FirstByteTimeout = 60 * time.Second
	IdleTimeout      = 90 * time.Second
)

var errRedirect = errors.New("redirect to another host")

// NewHTTPClient is the client of the providers: the timeouts above, and a redirect followed only
// on the same host (a key is never sent anywhere else).
func NewHTTPClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = (&net.Dialer{Timeout: ConnectTimeout, KeepAlive: 30 * time.Second}).DialContext
	tr.TLSHandshakeTimeout = ConnectTimeout
	tr.ResponseHeaderTimeout = FirstByteTimeout
	tr.IdleConnTimeout = 60 * time.Second
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 || req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
				return errRedirect
			}
			return nil
		},
	}
}

// CheckBase says whether a base URL may be used: https anywhere; plain http only to the system
// itself or a machine of the local network (an Ollama on the LAN). withKey makes no difference
// to the answer - the page warns about a key on plain http.
func CheckBase(kind, base string, withKey bool) error {
	if base == "" {
		if DefaultBase(kind) == "" {
			return &Error{Code: CodeConfig, Msg: "the provider needs an address"}
		}
		return nil
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return &Error{Code: CodeConfig, Msg: fmt.Sprintf("%q is not an address such as https://host/v1", base)}
	}
	if metadata(u.Hostname()) {
		return &Error{Code: CodeConfig, Msg: "a link-local address cannot be a provider"}
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if Local(u.Hostname()) {
			return nil
		}
		return &Error{Code: CodeConfig, Msg: "plain http only to a machine of the local network; use https"}
	}
	return &Error{Code: CodeConfig, Msg: fmt.Sprintf("%q is not an http(s) address", base)}
}

// metadata says whether a host is a link-local address: where cloud and container platforms
// serve credentials (169.254.169.254). No model server lives there, so no request goes there.
func metadata(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified())
}

// Local says whether a host is the system itself or a machine of the local network: a loopback
// or private address, or a name without a dot or in a local domain.
func Local(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate()
	}
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" || !strings.Contains(h, ".") {
		return true
	}
	for _, d := range []string{".local", ".lan", ".home.arpa", ".internal", ".localdomain", ".fritz.box"} {
		if strings.HasSuffix(h, d) {
			return true
		}
	}
	return false
}

// Redact removes a key from a text (an error message that echoes a request).
func Redact(text, key string) string {
	if key == "" || len(key) < 6 {
		return text
	}
	return strings.ReplaceAll(text, key, "[key]")
}

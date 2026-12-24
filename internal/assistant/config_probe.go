package assistant

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// "Verbindung testen" and "Liste laden". Both make the server send a request to an address an
// admin typed, and the server sits in the household's network: that is wanted (a local model),
// but the two must not become a way to read what other services there answer. So a page gets
// only what it needs: ok or a named failure, and model ids of a plain shape. What a server at an
// address of the admin's choosing wrote into its error never reaches the page; only a provider at
// its kind's own address (Anthropic, OpenAI, OpenRouter) is quoted, with the key removed.

// ProbeTimeout bounds a connection test and a model list.
var ProbeTimeout = 45 * time.Second

// ProbeResult is the outcome of a connection test or a model list.
type ProbeResult struct {
	OK bool `json:"ok"`
	// Code names the failure (llm.Code…): config, network, auth, rate, model, request, provider,
	// clock, timeout, empty, redirect, no-tools, refusal.
	Code string `json:"code,omitempty"`
	// Message says it in a sentence (English; the page has its own words per code).
	Message string `json:"message,omitempty"`
	// Status is the HTTP status of the provider's answer (0: none).
	Status int `json:"status,omitempty"`
	// Model is the model that was asked.
	Model string `json:"model,omitempty"`
	// MS is how long the answer took.
	MS    int        `json:"ms,omitempty"`
	Usage *llm.Usage `json:"usage,omitempty"`
	// Models is the list, for "Liste laden".
	Models []llm.Model `json:"models,omitempty"`
}

// plain is what a page is told of a failure at an address of the admin's choosing.
var plain = map[string]string{
	llm.CodeConfig:   "the settings cannot work",
	llm.CodeNetwork:  "no connection to the address",
	llm.CodeAuth:     "the key was refused",
	llm.CodeRate:     "the provider is busy or the limit of the key is reached",
	llm.CodeModel:    "the address does not know this model or this interface",
	llm.CodeRequest:  "the provider refused the request",
	llm.CodeProvider: "the provider failed or answered something else than expected",
	llm.CodeClock:    "the provider's certificate is not valid at the server's time: is the clock right?",
	llm.CodeStopped:  "stopped",
	llm.CodeTimeout:  "the provider did not answer in time",
	llm.CodeEmpty:    "the model answered nothing",
	llm.CodeRedirect: "the address redirects to another host; it was not followed",
	llm.CodeNoTools:  "the model does not support tools, which the assistant needs",
	llm.CodeRefusal:  "the model declined to answer",
}

// trusted says a provider is at its kind's own address: what it answers may be quoted.
func trusted(p ProviderConfig) bool { return p.BaseURL == "" && llm.DefaultBase(p.Kind) != "" }

// failure turns a provider's error into what the page may see.
func failure(p ProviderConfig, err error) ProbeResult {
	res := ProbeResult{Code: llm.CodeOf(err), Model: modelOf(p)}
	if e, ok := err.(*llm.Error); ok {
		res.Status = e.Status
	}
	res.Message = plain[res.Code]
	if trusted(p) || res.Code == llm.CodeConfig {
		res.Message = clip(llm.Redact(err.Error(), p.Key), 300)
	}
	if res.Message == "" {
		res.Message = plain[llm.CodeProvider]
	}
	return res
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// Probe sends one tiny request with one tool and says what failed: the address, the key, the
// model, tool support. The answer's text is not returned.
func (s *Settings) Probe(ctx context.Context, prov llm.Provider, p ProviderConfig) ProbeResult {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	ping := llm.Tool{Name: "ping", Description: "Not needed for this test.", Schema: map[string]any{"type": "object", "properties": map[string]any{}}}
	sess := prov.NewSession(llm.System{Static: "This is a connection test of BeeProject's assistant."}, []llm.Tool{ping})
	sess.User("Reply with the single word OK.")
	start := time.Now()
	step, err := sess.Step(ctx, nil)
	ms := int(time.Since(start).Milliseconds())
	if step.Usage.Tokens() > 0 {
		cost, _ := llm.Cost(p.Kind, modelOf(p), step.Usage)
		s.AddUsage(step.Usage, cost)
	}
	if err != nil {
		res := failure(p, err)
		res.MS = ms
		s.logf("assistant: connection test of %s provider failed: %s: %s", p.Kind, res.Code, llm.Redact(err.Error(), p.Key))
		return res
	}
	u := step.Usage
	return ProbeResult{OK: true, Model: modelOf(p), MS: ms, Usage: &u}
}

// MaxModels bounds a model list.
const MaxModels = 500

// modelID is the shape of a model id: letters, digits and the punctuation the providers use.
var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@~+-]{0,199}$`)

// Models answers the provider's model list: ids of a plain shape, and the names, windows and
// prices only of a provider at its kind's own address.
func (s *Settings) Models(ctx context.Context, prov llm.Provider, p ProviderConfig) ProbeResult {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	ms, err := prov.Models(ctx)
	if err != nil {
		s.logf("assistant: model list of %s provider failed: %s: %s", p.Kind, llm.CodeOf(err), llm.Redact(err.Error(), p.Key))
		return failure(p, err)
	}
	res := ProbeResult{OK: true, Models: []llm.Model{}}
	for _, m := range ms {
		if !modelID.MatchString(m.ID) {
			continue
		}
		if !trusted(p) {
			m = llm.Model{ID: m.ID, Context: m.Context}
		} else {
			m.Name = clip(strings.Join(strings.Fields(m.Name), " "), 100)
		}
		if m.Context < 0 || m.Context > 1<<31 {
			m.Context = 0
		}
		res.Models = append(res.Models, m)
		if len(res.Models) >= MaxModels {
			break
		}
	}
	return res
}

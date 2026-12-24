package llm

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"
)

// A stored transcript: the request's prefix (system prompt and tool definitions) and the
// provider's own messages, as they were sent and received, with the wire format they are in.
// BeeProject keeps conversations in its database, so a session must survive a restart, a deploy
// and a change of the settings.
//
// Everything is raw JSON on purpose. Current Claude models bind each thinking block to the
// conversation that produced it - the system prompt, the tools and every message before it - and
// refuse a request in which any of that differs (B-18: "Invalid signature in thinking block. The
// block is bound to a different conversation"). So the prefix belongs to the transcript: it is
// rendered once, when the session is made, stored with the messages and sent again byte for byte
// for as long as the transcript lives, whatever the prompt and the tools of the running build
// have become. The same frozen prefix is what lets the provider's prompt cache hit.
//
// Version 1 (before B-18) held only the messages; Resume refuses it with ErrPrefix and Redeclare
// takes it.

// Wire formats of a transcript.
const (
	formatAnthropic = "anthropic"
	formatChat      = "chat"
)

// MaxTranscript bounds a transcript that is resumed (a conversation ends at its budget long
// before).
const MaxTranscript = 64 << 20

// ErrTranscript says a stored transcript cannot be resumed with this provider: it is of the
// other wire format, or damaged. The conversation's text is still the caller's; only the
// provider's memory of it starts anew.
var ErrTranscript = errors.New("the stored conversation does not fit this provider")

// ErrPrefix says a stored transcript carries no system prompt and tools (it was stored before
// they were kept with it), so it cannot go on as it is: Redeclare gives it new ones.
var ErrPrefix = errors.New("the stored conversation has no system prompt and tools of its own")

type transcript struct {
	V      int    `json:"v"`
	Format string `json:"format"`
	// System and Tools are the prefix as sent: Anthropic's system blocks and tool definitions
	// (the provider's web tools among them), or the chat format's system message and functions.
	System   []json.RawMessage `json:"system,omitempty"`
	Tools    []json.RawMessage `json:"tools,omitempty"`
	Messages []json.RawMessage `json:"messages"`
}

func encodeTranscript(format string, system, tools, msgs []json.RawMessage) ([]byte, error) {
	if msgs == nil {
		msgs = []json.RawMessage{}
	}
	return json.Marshal(transcript{V: 2, Format: format, System: system, Tools: tools, Messages: msgs})
}

// decodeTranscript reads a transcript of a format. A version 1 transcript has no prefix
// (t.System is nil).
func decodeTranscript(format string, data []byte) (*transcript, error) {
	if len(data) > MaxTranscript {
		return nil, fmt.Errorf("%w: it is too long", ErrTranscript)
	}
	var t transcript
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrTranscript, err)
	}
	if (t.V != 1 && t.V != 2) || (format != "" && t.Format != format) {
		return nil, fmt.Errorf("%w: it is a %q conversation", ErrTranscript, t.Format)
	}
	if t.V == 1 {
		t.System, t.Tools = nil, nil
	}
	return &t, nil
}

// StripThinking answers a transcript without the model's reasoning: Anthropic's thinking and
// redacted_thinking blocks, the chat format's reasoning details. Everything else stays - the
// prefix, the texts, the tool calls and their results. It is the provider's documented way out
// when thinking blocks no longer belong to the conversation they are sent with ("strip every
// thinking block from the history, then retry"): removing all of them is allowed, and the model
// answers without that reasoning. An answer that was nothing but reasoning is left out whole.
// n is the number of blocks removed.
func StripThinking(data []byte) (out []byte, n int, err error) {
	t, err := decodeTranscript("", data)
	if err != nil {
		return nil, 0, err
	}
	kept := make([]json.RawMessage, 0, len(t.Messages))
	for _, raw := range t.Messages {
		var m map[string]json.RawMessage
		if json.Unmarshal(raw, &m) != nil || string(m["role"]) != `"assistant"` {
			kept = append(kept, raw)
			continue
		}
		removed := 0
		for _, k := range []string{"reasoning_details", "reasoning"} {
			if _, ok := m[k]; ok && t.Format == formatChat {
				delete(m, k)
				removed++
			}
		}
		var blocks []json.RawMessage
		if t.Format == formatAnthropic && json.Unmarshal(m["content"], &blocks) == nil {
			rest := make([]json.RawMessage, 0, len(blocks))
			for _, b := range blocks {
				var head struct {
					Type string `json:"type"`
				}
				if json.Unmarshal(b, &head) == nil && (head.Type == "thinking" || head.Type == "redacted_thinking") {
					removed++
					continue
				}
				rest = append(rest, b)
			}
			if removed > 0 && len(rest) == 0 {
				n += removed
				continue
			}
			m["content"], _ = json.Marshal(rest)
		}
		if removed == 0 {
			kept = append(kept, raw)
			continue
		}
		n += removed
		b, err := json.Marshal(m)
		if err != nil {
			return nil, 0, err
		}
		kept = append(kept, b)
	}
	t.Messages = kept
	if t.V == 1 {
		out, err = json.Marshal(transcript{V: 1, Format: t.Format, Messages: kept})
	} else {
		out, err = encodeTranscript(t.Format, t.System, t.Tools, kept)
	}
	return out, n, err
}

func (s *anthropicSession) Transcript() ([]byte, error) {
	msgs := make([]json.RawMessage, 0, len(s.messages))
	for _, m := range s.messages {
		b, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, b)
	}
	return encodeTranscript(formatAnthropic, s.system, s.tools, msgs)
}

func (p *anthropicProvider) resume(s *anthropicSession, msgs []json.RawMessage) *anthropicSession {
	for _, raw := range msgs {
		// the stored bytes are what is sent: nothing is parsed into fields and written again
		s.messages = append(s.messages, param.Override[anthropic.MessageParam](raw))
		s.size += len(raw)
	}
	return s
}

func (p *anthropicProvider) Resume(data []byte) (Session, error) {
	t, err := decodeTranscript(formatAnthropic, data)
	if err != nil {
		return nil, err
	}
	if len(t.System) == 0 {
		return nil, ErrPrefix
	}
	return p.resume(&anthropicSession{p: p, system: t.System, tools: t.Tools}, t.Messages), nil
}

func (p *anthropicProvider) Redeclare(sys System, tools []Tool, data []byte) (Session, error) {
	stripped, _, err := StripThinking(data)
	if err != nil {
		return nil, err
	}
	t, err := decodeTranscript(formatAnthropic, stripped)
	if err != nil {
		return nil, err
	}
	return p.resume(p.NewSession(sys, tools).(*anthropicSession), t.Messages), nil
}

func (s *oaiSession) Transcript() ([]byte, error) {
	return encodeTranscript(formatChat, []json.RawMessage{s.system}, s.tools, s.messages)
}

func (p *openAIProvider) resume(s *oaiSession, msgs []json.RawMessage) *oaiSession {
	for _, raw := range msgs {
		s.messages = append(s.messages, raw)
		s.size += len(raw)
	}
	return s
}

func (p *openAIProvider) Resume(data []byte) (Session, error) {
	t, err := decodeTranscript(formatChat, data)
	if err != nil {
		return nil, err
	}
	if len(t.System) != 1 {
		return nil, ErrPrefix
	}
	return p.resume(&oaiSession{p: p, system: t.System[0], tools: t.Tools}, t.Messages), nil
}

func (p *openAIProvider) Redeclare(sys System, tools []Tool, data []byte) (Session, error) {
	stripped, _, err := StripThinking(data)
	if err != nil {
		return nil, err
	}
	t, err := decodeTranscript(formatChat, stripped)
	if err != nil {
		return nil, err
	}
	return p.resume(p.NewSession(sys, tools).(*oaiSession), t.Messages), nil
}

package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// A conversation's prefix is append-only (B-18). Current Claude models bind the reasoning of
// every answer to the conversation it was produced in - the system prompt, the tool definitions
// and all messages before it - and refuse a request that sends that reasoning back under
// anything else ("Invalid signature in thinking block. The block is bound to a different
// conversation"). So a session's system prompt and tools are rendered once and stored with its
// transcript (llm's transcript), and every later request of that transcript sends those bytes:
// after a restart, a deploy with another prompt or other tool definitions, a changed setting, a
// new note. The provider's prompt cache rests on the same thing.
//
// What can change the prompt or the tools between two turns, and what happens then:
//
//   - a new build (prompt text, tool names, descriptions, schemas): nothing; a running
//     conversation keeps what it was declared with, a new one gets the new build's. A tool the
//     build no longer has answers "there is no tool".
//   - the person's name, their projects and roles, write access "ask" or "always", the
//     household's and the person's own instructions: the conversation is told with the next
//     message, in the context block (changes).
//   - the memory notes: nothing; a new note counts from the next conversation.
//   - the date, the page language, the open page: they were never in the prompt; they go with
//     every message.
//   - the model, the effort, the key, the provider's address: not part of the prefix; the same
//     transcript goes on.
//   - something the instance allows is switched ON (write access, the wiki, web research, a kind
//     of notes) or the web tools' settings change: the tools must change, so the session is
//     declared anew with the transcript's messages, without the model's earlier reasoning
//     (llm.Provider.Redeclare). The conversation keeps everything it read.
//   - something is switched OFF: a conversation must not keep a tool, or what a tool returned,
//     that was taken away. It goes on in a new session that is told the earlier questions and
//     answers as texts (earlier.go), silently.
//   - the provider's wire format changes: the same new session from the texts.
//
// declared is the record of that: what the stored transcript's prefix offers, and what the model
// was told last about each fact.

// declared describes the prefix of a transcript.
type declared struct {
	// Write: a proposing tool is declared. Wiki: the wiki tools. Personal, Shared: the memory
	// tools take that scope.
	Write    bool `json:"write,omitempty"`
	Wiki     bool `json:"wiki,omitempty"`
	Personal bool `json:"personal,omitempty"`
	Shared   bool `json:"shared,omitempty"`
	// Web is the provider's web tools as declared ("" for none): their settings are part of
	// the tool definitions.
	Web string `json:"web,omitempty"`
	// Files: the tools for attached files. A conversation from before there were any gets them with
	// its first attachment.
	Files bool `json:"files,omitempty"`
	// Facts is what the model was told last, by fact: a digest of the text.
	Facts map[string]string `json:"facts,omitempty"`
}

func (d *declared) clone() *declared {
	if d == nil {
		return nil
	}
	cp := *d
	cp.Facts = make(map[string]string, len(d.Facts))
	for k, v := range d.Facts {
		cp.Facts[k] = v
	}
	return &cp
}

// offers says both prefixes offer the same tools.
func (d *declared) offers(o *declared) bool {
	return d.Write == o.Write && d.Wiki == o.Wiki && d.Personal == o.Personal && d.Shared == o.Shared && d.Web == o.Web
}

// withdrawn says o takes away something d offers.
func (d *declared) withdrawn(o *declared) bool {
	return d.Write && !o.Write || d.Wiki && !o.Wiki || d.Personal && !o.Personal || d.Shared && !o.Shared || d.Web != "" && o.Web == ""
}

func factDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:8])
}

// declare answers what a session made now would be declared with.
func (a *Assistant) declare(ctx context.Context, t *turn, cfg llm.Config) *declared {
	d := &declared{
		Write:    a.o.Applier != nil && (t.access.Write == WriteAsk || t.access.Write == WriteAlways),
		Wiki:     t.access.Wiki,
		Personal: t.settings.Notes,
		Shared:   t.access.SharedNotes,
		Files:    len(FilesTaken(cfg)) > 0,
		Facts:    map[string]string{},
	}
	if cfg.Web != nil {
		b, _ := json.Marshal(cfg.Web)
		d.Web = string(b)
	}
	return d
}

// told notes that the model knows every fact as it is now: its prompt was just rendered.
func (a *Assistant) told(ctx context.Context, t *turn, d *declared) {
	for _, f := range a.facts(ctx, t) {
		d.Facts[f.key] = factDigest(f.text)
	}
}

// changes answers what differs by now from what the conversation's model was told, for the
// context block of the next message, and notes it as told.
func (a *Assistant) changes(ctx context.Context, t *turn) string {
	c := t.c
	c.mu.Lock()
	d := c.declared.clone()
	c.mu.Unlock()
	if d == nil {
		return ""
	}
	var b strings.Builder
	for _, f := range a.facts(ctx, t) {
		if f.fixed || d.Facts[f.key] == factDigest(f.text) {
			continue
		}
		d.Facts[f.key] = factDigest(f.text)
		text := strings.TrimSpace(f.text)
		if text == "" {
			text = strings.TrimSpace(f.gone)
		}
		if text != "" {
			b.WriteString(indent(text) + "\n")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	c.mu.Lock()
	if c.declared != nil {
		c.declared.Facts = d.Facts
	}
	c.mu.Unlock()
	return "changed since this conversation began (the app says so; each replaces what your instructions say about it):\n" + b.String()
}

// connOf names the provider a session talks to: when it changes, the session is made anew from
// its transcript.
func connOf(info ProviderInfo, cfg llm.Config) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%d|%s", info.ID, cfg.Kind, cfg.BaseURL, cfg.Model, cfg.Effort, cfg.MaxTokens, factDigest(cfg.Key))
}

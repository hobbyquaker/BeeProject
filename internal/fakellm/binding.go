package fakellm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Preserved thinking, as the real API enforces it (B-18). A thinking block the fake gives out
// is bound to the conversation it was produced in: the system prompt, the set of tools and every
// message before it. A request that sends the block back under anything else is refused with
// Anthropic's error, in its words. The record is in the signature itself, so it holds across a
// restart of whoever mounts the fake.
//
// What counts and what does not follows the provider's documentation: tools are compared as a
// set keyed by name (their order is free), cache_control markers are ignored, a string is the
// same as one text block, text is compared without its outer whitespace, messages of the same
// role in a row are one turn, and the thinking blocks themselves are not part of the record -
// but each names the one before it, so blocks may be left out from the front or the back of a
// conversation, or all of them, and never from the middle.
//
// The chat format carries the same binding in reasoning_details[].signature, as a router does
// that passes Anthropic's reasoning through.

// binding is what a request binds a thinking block to.
type binding struct {
	system, tools string
	// items are the conversation's content blocks in order, each with its role; sums[i] is the
	// digest of the first i of them
	sums []string
	// refs are the thinking blocks the request sends back
	refs []thinkRef
	// problem is what is wrong with the request's shape, in the provider's words ("" when fine)
	problem string
}

type thinkRef struct {
	path string
	sig  string
	at   int
}

func digest(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// canon renders a JSON value the way the check compares it: without cache_control markers, keys
// in order, the text of text blocks without outer whitespace.
func canon(v any) string {
	b, _ := json.Marshal(clean(v))
	return string(b)
}

func clean(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if k == "cache_control" {
				continue
			}
			out[k] = clean(e)
		}
		if out["type"] == "text" {
			if s, ok := out["text"].(string); ok {
				out["text"] = strings.TrimSpace(s)
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = clean(e)
		}
		return out
	}
	return v
}

// blocksOf answers a content as blocks: a string is one text block.
func blocksOf(raw json.RawMessage) []map[string]any {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []map[string]any{{"type": "text", "text": s}}
	}
	var bs []map[string]any
	_ = json.Unmarshal(raw, &bs)
	return bs
}

func (b *binding) add(item string) {
	last := ""
	if n := len(b.sums); n > 0 {
		last = b.sums[n-1]
	}
	b.sums = append(b.sums, digest(last, item))
}

func (b *binding) sum(at int) string {
	if at <= 0 || len(b.sums) == 0 {
		return digest()
	}
	return b.sums[at-1]
}

func toolSet(tools []map[string]any, name func(map[string]any) string) string {
	lines := make([]string, 0, len(tools))
	for _, t := range tools {
		lines = append(lines, name(t)+"="+canon(t))
	}
	sort.Strings(lines)
	return digest(lines...)
}

// bindAnthropic reads a Messages API request.
func bindAnthropic(body []byte) *binding {
	var req struct {
		System   json.RawMessage  `json:"system"`
		Tools    []map[string]any `json:"tools"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(body, &req)
	b := &binding{}
	var sys []string
	for _, blk := range blocksOf(req.System) {
		if t, _ := blk["text"].(string); strings.TrimSpace(t) != "" {
			sys = append(sys, strings.TrimSpace(t))
		}
	}
	b.system = digest(sys...)
	b.tools = toolSet(req.Tools, func(t map[string]any) string { s, _ := t["name"].(string); return s })

	// the shape: the first turn is the user's; every tool call is answered in the turn that
	// follows it, the answers first; nothing answers a call that was not made
	type turn struct {
		role          string
		first         int
		uses, results []string
		lateResult    bool
	}
	var turns []*turn
	for i, m := range req.Messages {
		var cur *turn
		if n := len(turns); n > 0 && turns[n-1].role == m.Role {
			cur = turns[n-1]
		} else {
			cur = &turn{role: m.Role, first: i}
			turns = append(turns, cur)
		}
		other := len(cur.results) < len(cur.uses) // never true for a user turn; keeps vet quiet
		_ = other
		seenOther := false
		for j, blk := range blocksOf(m.Content) {
			typ, _ := blk["type"].(string)
			switch typ {
			case "thinking", "redacted_thinking":
				if m.Role == "assistant" {
					sig, _ := blk["signature"].(string)
					b.refs = append(b.refs, thinkRef{path: fmt.Sprintf("messages.%d.content.%d", i, j), sig: sig, at: len(b.sums)})
				}
				continue
			case "text":
				if t, _ := blk["text"].(string); strings.TrimSpace(t) == "" {
					continue
				}
				seenOther = true
			case "tool_use":
				id, _ := blk["id"].(string)
				cur.uses = append(cur.uses, id)
			case "tool_result":
				id, _ := blk["tool_use_id"].(string)
				cur.results = append(cur.results, id)
				if seenOther {
					cur.lateResult = true
				}
			default:
				seenOther = true
			}
			b.add(m.Role + ":" + canon(blk))
		}
	}
	for k, t := range turns {
		if k == 0 && t.role != "user" {
			b.problem = "messages: first message must use the \"user\" role"
			break
		}
		var asked []string
		if k > 0 {
			asked = turns[k-1].uses
		}
		if t.role == "user" {
			for _, id := range t.results {
				if !contains(asked, id) {
					b.problem = fmt.Sprintf("messages.%d: unexpected `tool_use_id` found in `tool_result` blocks: %s. Each `tool_result` block must have a corresponding `tool_use` block in the previous message.", t.first, id)
				}
			}
			if t.lateResult {
				b.problem = fmt.Sprintf("messages.%d: `tool_result` blocks must come first in the content of the message that answers tool calls.", t.first)
			}
		}
		if t.role == "assistant" && len(t.uses) > 0 {
			var answered []string
			if k+1 < len(turns) {
				answered = turns[k+1].results
			}
			var open []string
			for _, id := range t.uses {
				if !contains(answered, id) {
					open = append(open, id)
				}
			}
			if len(open) > 0 {
				b.problem = fmt.Sprintf("messages.%d: `tool_use` ids were found without `tool_result` blocks immediately after: %s. Each `tool_use` block must have a corresponding `tool_result` block in the next message.", t.first, strings.Join(open, ", "))
			}
		}
		if b.problem != "" {
			break
		}
	}
	return b
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// bindChat reads a chat-completions request.
func bindChat(body []byte) *binding {
	var req struct {
		Tools    []map[string]any `json:"tools"`
		Messages []map[string]any `json:"messages"`
	}
	_ = json.Unmarshal(body, &req)
	b := &binding{}
	var sys []string
	for i, m := range req.Messages {
		if m["role"] == "system" {
			raw, _ := json.Marshal(m["content"])
			for _, blk := range blocksOf(raw) {
				if t, _ := blk["text"].(string); strings.TrimSpace(t) != "" {
					sys = append(sys, strings.TrimSpace(t))
				}
			}
			continue
		}
		if details, ok := m["reasoning_details"].([]any); ok && m["role"] == "assistant" {
			for j, d := range details {
				if dm, ok := d.(map[string]any); ok {
					if sig, ok := dm["signature"].(string); ok {
						b.refs = append(b.refs, thinkRef{path: fmt.Sprintf("messages.%d.reasoning_details.%d", i, j), sig: sig, at: len(b.sums)})
					}
				}
			}
		}
		rest := map[string]any{}
		for k, v := range m {
			if k != "reasoning_details" && k != "reasoning" {
				rest[k] = v
			}
		}
		b.add(canon(rest))
	}
	b.system = digest(sys...)
	b.tools = toolSet(req.Tools, func(t map[string]any) string {
		f, _ := t["function"].(map[string]any)
		s, _ := f["name"].(string)
		return s
	})
	return b
}

// mint answers the signature of a thinking block produced for the request as answer n.
func (b *binding) mint(n int) string {
	prev := 0
	if k := len(b.refs); k > 0 {
		prev, _, _, _, _, _ = parseSig(b.refs[k-1].sig)
	}
	return fmt.Sprintf("sig_%d_%s_%s_%s_%d", n, b.system, b.tools, b.sum(len(b.sums)), prev)
}

func parseSig(sig string) (n int, system, tools, msgs string, prev int, ok bool) {
	p := strings.Split(sig, "_")
	if len(p) != 6 || p[0] != "sig" {
		return 0, "", "", "", 0, false
	}
	n, err1 := strconv.Atoi(p[1])
	prev, err2 := strconv.Atoi(p[5])
	return n, p[2], p[3], p[4], prev, err1 == nil && err2 == nil
}

// check answers the provider's refusal of a request whose thinking blocks do not belong to it
// ("" when all do).
func (b *binding) check() string {
	const bound = "Invalid `signature` in `thinking` block. The block is bound to a different conversation. Remove the block, or set `thinking.block_binding.prefix_mismatch_behavior` to \"drop_block\". That setting requires the `thinking-binding-controls-2026-08-01` value in the `anthropic-beta` header."
	last := 0
	for k, r := range b.refs {
		n, system, tools, msgs, prev, ok := parseSig(r.sig)
		if !ok {
			return r.path + ": Invalid `signature` in `thinking` block."
		}
		why := ""
		switch {
		case system != b.system && tools != b.tools:
			why = " The system prompt and the tools list both differ from when this block was created."
		case system != b.system:
			why = " The system prompt differs from when this block was created."
		case tools != b.tools:
			why = " The tools list differs from when this block was created."
		case msgs != b.sum(r.at):
			why = " Content that preceded this block when it was created is missing from this request or was changed."
		case k > 0 && prev != last:
			// a block was taken out of the middle, or the order changed
			why = " "
		}
		if why != "" {
			return r.path + ": " + bound + strings.TrimRight(why, " ")
		}
		last = n
	}
	return ""
}

package fakellm

import (
	"encoding/json"
	"strings"
	"testing"
)

// The fake refuses what Anthropic refuses and takes what it takes (the provider's documentation
// on preserved thinking): the rules a harness is tested against.
func TestBinding(t *testing.T) {
	type msg = map[string]any
	text := func(s string) msg { return msg{"type": "text", "text": s} }
	tool := func(name, desc string) msg {
		return msg{"name": name, "description": desc, "input_schema": msg{"type": "object"}}
	}
	body := func(system any, tools []msg, messages ...msg) []byte {
		b, _ := json.Marshal(msg{"system": system, "tools": tools, "messages": messages})
		return b
	}
	user := func(blocks ...msg) msg { return msg{"role": "user", "content": blocks} }
	asst := func(blocks ...msg) msg { return msg{"role": "assistant", "content": blocks} }
	think := func(sig string) msg { return msg{"type": "thinking", "thinking": "", "signature": sig} }

	tools := []msg{tool("a", "A"), tool("b", "B")}
	sys := []msg{{"type": "text", "text": "static", "cache_control": msg{"type": "ephemeral"}}, text("dynamic")}
	q1 := user(text("one"))
	sig1 := bindAnthropic(body(sys, tools, q1)).mint(1)
	a1 := asst(think(sig1), text("first"))
	q2 := user(text("two"))
	sig2 := bindAnthropic(body(sys, tools, q1, a1, q2)).mint(2)
	a2 := asst(think(sig2), text("second"))
	q3 := user(text("three"))
	sig3 := bindAnthropic(body(sys, tools, q1, a1, q2, a2, q3)).mint(3)
	a3 := asst(think(sig3), text("third"))
	q4 := user(text("four"))
	all := []msg{q1, a1, q2, a2, q3, a3, q4}

	accepted := map[string][]byte{
		"unchanged":                    body(sys, tools, all...),
		"tools in another order":       body(sys, []msg{tools[1], tools[0]}, all...),
		"cache markers moved":          body([]msg{text("static"), text("dynamic")}, tools, all...),
		"outer whitespace of a text":   body([]msg{text("static\n"), text(" dynamic")}, tools, all...),
		"thinking left out, oldest":    body(sys, tools, q1, asst(text("first")), q2, a2, q3, a3, q4),
		"thinking left out, newest":    body(sys, tools, q1, a1, q2, a2, q3, asst(text("third")), q4),
		"thinking left out, all":       body(sys, tools, q1, asst(text("first")), q2, asst(text("second")), q3, asst(text("third")), q4),
		"a user turn in two messages":  body(sys, tools, q1, a1, q2, a2, q3, a3, user(text("four")), user(text("five"))),
		"a string for one text block":  body(sys, tools, msg{"role": "user", "content": "one"}, a1, q2, a2, q3, a3, q4),
		"a system string of one block": body("x", tools, q1),
	}
	for name, b := range accepted {
		bd := bindAnthropic(b)
		if bd.problem != "" || bd.check() != "" {
			t.Errorf("%s: refused: %s%s", name, bd.problem, bd.check())
		}
	}
	const bound = "The block is bound to a different conversation."
	refused := map[string]struct {
		body []byte
		want string
	}{
		"the system prompt rendered anew": {body([]msg{text("static"), text("dynamic, later")}, tools, all...), "messages.1.content.0: Invalid `signature` in `thinking` block. " + bound + " Remove the block, or set `thinking.block_binding.prefix_mismatch_behavior` to \"drop_block\". That setting requires the `thinking-binding-controls-2026-08-01` value in the `anthropic-beta` header. The system prompt differs"},
		"a tool added":                    {body(sys, append([]msg{tool("c", "C")}, tools...), all...), "The tools list differs"},
		"a tool removed":                  {body(sys, tools[:1], all...), "The tools list differs"},
		"a tool's description reworded":   {body(sys, []msg{tool("a", "A."), tools[1]}, all...), "The tools list differs"},
		"both":                            {body("other", nil, all...), "The system prompt and the tools list both differ from when this block was created."},
		"an earlier message edited":       {body(sys, tools, user(text("one, edited")), a1, q2, a2, q3, a3, q4), "messages.1.content.0: Invalid `signature` in `thinking` block. " + bound},
		"an earlier message removed":      {body(sys, tools, q2, a2, q3, a3, q4), "messages.1.content.0"},
		"a later answer edited":           {body(sys, tools, q1, a1, q2, asst(think(sig2), text("second, edited")), q3, a3, q4), "messages.5.content.0"},
		"thinking left out of the middle": {body(sys, tools, q1, a1, q2, asst(text("second")), q3, a3, q4), "messages.5.content.0: Invalid `signature` in `thinking` block. " + bound},
		"a signature of another server":   {body(sys, tools, q1, asst(think("sig-1"), text("first")), q2), "messages.1.content.0: Invalid `signature` in `thinking` block."},
	}
	for name, tc := range refused {
		bd := bindAnthropic(tc.body)
		if got := bd.check(); !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}

	// the shape of a conversation with tools
	use := msg{"type": "tool_use", "id": "t1", "name": "a", "input": msg{}}
	result := msg{"type": "tool_result", "tool_use_id": "t1", "content": "ok"}
	shapes := map[string]struct {
		body []byte
		want string
	}{
		"answered":                             {body(sys, tools, q1, asst(use), user(result)), ""},
		"answered, then the person, two turns": {body(sys, tools, q1, asst(use), user(result), user(text("and?"))), ""},
		"answered, text after":                 {body(sys, tools, q1, asst(use), user(result, text("and?"))), ""},
		"not answered":                         {body(sys, tools, q1, asst(use), user(text("and?"))), "`tool_use` ids were found without `tool_result` blocks immediately after: t1"},
		"not answered, last":                   {body(sys, tools, q1, asst(use)), "`tool_use` ids were found without `tool_result` blocks immediately after: t1"},
		"text before the answer":               {body(sys, tools, q1, asst(use), user(text("and?"), result)), "`tool_result` blocks must come first"},
		"an answer to nothing":                 {body(sys, tools, q1, asst(text("x")), user(result)), "unexpected `tool_use_id` found in `tool_result` blocks: t1"},
		"begins with the assistant":            {body(sys, tools, asst(text("x")), q1), "first message must use the \"user\" role"},
	}
	for name, tc := range shapes {
		got := bindAnthropic(tc.body).problem
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

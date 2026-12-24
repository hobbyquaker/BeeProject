package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// prefixOf answers what a request binds the model's reasoning to besides the messages: the
// system prompt and the tools.
func prefixOf(t *testing.T, kind string, req json.RawMessage) string {
	t.Helper()
	var r struct {
		System   json.RawMessage   `json:"system"`
		Tools    json.RawMessage   `json:"tools"`
		Messages []json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(req, &r); err != nil {
		t.Fatal(err)
	}
	if kind != llm.KindAnthropic {
		return string(r.Messages[0]) + string(r.Tools)
	}
	return string(r.System) + string(r.Tools)
}

// B-18: a transcript carries the system prompt and the tools it was made with, and a resumed
// session sends those - not what the running build would render. The fake refuses, like the
// API, a thinking block that comes back under another prefix.
func TestPrefixBelongsToTheTranscript(t *testing.T) {
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			f, ts := fake(t, fakellm.Script{Rules: []fakellm.Rule{
				{When: "result:list_programs", Reply: fakellm.Reply{Text: "two programs", Thinking: true}},
				{When: "list", Times: 1, Reply: fakellm.Reply{Thinking: true, Calls: []fakellm.Call{{Name: "list_programs", Input: json.RawMessage(`{"query":"a"}`)}}}},
				{When: "", Reply: fakellm.Reply{Text: "fine", Thinking: true}},
			}})
			ctx := context.Background()
			sys := llm.System{Static: "static", Dynamic: "dynamic: 3 programs"}
			s := provider(t, ts, kind, "").NewSession(sys, tools)
			s.User("list")
			step, err := s.Step(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			s.Results([]llm.ToolResult{{ID: step.Calls[0].ID, Content: "a, b"}})
			if _, err = s.Step(ctx, nil); err != nil {
				t.Fatal(err)
			}
			stored, _ := s.Transcript()
			first := prefixOf(t, kind, f.Requests()[0])

			// resumed: the stored prefix, byte for byte
			f.Reset()
			s2, err := provider(t, ts, kind, "").Resume(stored)
			if err != nil {
				t.Fatal(err)
			}
			s2.User("more")
			if _, err := s2.Step(ctx, nil); err != nil {
				t.Fatalf("resumed: %v", err)
			}
			if got := prefixOf(t, kind, f.Requests()[0]); got != first {
				t.Errorf("the resumed session's prefix:\n%s\nwant\n%s", got, first)
			}

			// what the bug did: the same messages under a prompt rendered anew. Refused, in the
			// provider's words, and recognised as a refusal of the thinking blocks.
			for what, edit := range map[string][2]string{"system": {"dynamic: 3 programs", "dynamic: 4 programs"}, "tools": {`"lists"`, `"lists all"`}} {
				edited := strings.Replace(string(stored), edit[0], edit[1], 1)
				if edited == string(stored) {
					t.Fatalf("%s: the stored transcript has no %s", what, edit[0])
				}
				s3, err := provider(t, ts, kind, "").Resume([]byte(edited))
				if err != nil {
					t.Fatal(err)
				}
				s3.User("more")
				_, err = s3.Step(ctx, nil)
				if !llm.ThinkingRefused(err) || llm.CodeOf(err) != llm.CodeRequest || !strings.Contains(err.Error(), "bound to a different conversation") {
					t.Fatalf("%s changed under thinking blocks: %v", what, err)
				}
				// the remedy: the same conversation without the reasoning
				stripped, n, err := llm.StripThinking([]byte(edited))
				if err != nil || n != 2 {
					t.Fatalf("strip: %d %v", n, err)
				}
				s4, err := provider(t, ts, kind, "").Resume(stripped)
				if err != nil {
					t.Fatal(err)
				}
				s4.User("more")
				f.Reset()
				if _, err = s4.Step(ctx, nil); err != nil {
					t.Fatalf("%s: without the thinking blocks: %v", what, err)
				}
				if req := string(f.Requests()[0]); !strings.Contains(req, "a, b") || strings.Contains(req, `"signature"`) {
					t.Errorf("%s: the stripped request: %s", what, req)
				}
				// thinking made from here on belongs to the new prefix and comes back
				s4.User("again")
				if _, err = s4.Step(ctx, nil); err != nil {
					t.Fatalf("%s: the turn after: %v", what, err)
				}
			}

			// declared anew: another prompt and one more tool, the messages kept
			f.Reset()
			more := append([]llm.Tool{{Name: "new_tool", Description: "new", Schema: map[string]any{"type": "object", "properties": map[string]any{}}}}, tools...)
			s5, err := provider(t, ts, kind, "").Redeclare(llm.System{Static: "static 2", Dynamic: "dynamic 2"}, more, stored)
			if err != nil {
				t.Fatal(err)
			}
			s5.User("more")
			if _, err := s5.Step(ctx, nil); err != nil {
				t.Fatalf("declared anew: %v", err)
			}
			if req := string(f.Requests()[0]); !strings.Contains(req, "static 2") || !strings.Contains(req, "new_tool") || !strings.Contains(req, "a, b") || strings.Contains(req, `"signature"`) {
				t.Errorf("declared anew: %s", req)
			}
			again, _ := s5.Transcript()
			if !strings.Contains(string(again), "static 2") || strings.Contains(string(again), "dynamic: 3 programs") {
				t.Errorf("the new prefix is not stored: %s", again)
			}

			// a transcript stored before B-18 has no prefix: Resume says so, Redeclare takes it
			var v struct {
				Format   string            `json:"format"`
				Messages []json.RawMessage `json:"messages"`
			}
			_ = json.Unmarshal(stored, &v)
			old, _ := json.Marshal(map[string]any{"v": 1, "format": v.Format, "messages": v.Messages})
			if _, err := provider(t, ts, kind, "").Resume(old); !errors.Is(err, llm.ErrPrefix) {
				t.Errorf("a transcript without a prefix resumed: %v", err)
			}
			s6, err := provider(t, ts, kind, "").Redeclare(sys, tools, old)
			if err != nil {
				t.Fatal(err)
			}
			s6.User("more")
			if _, err := s6.Step(ctx, nil); err != nil {
				t.Fatalf("an old transcript declared anew: %v", err)
			}
		})
	}
}

func TestThinkingRefused(t *testing.T) {
	real := "messages.5.content.0: Invalid `signature` in `thinking` block. The block is bound to a different conversation. Remove the block, or set `thinking.block_binding.prefix_mismatch_behavior` to \"drop_block\". That setting requires the `thinking-binding-controls-2026-08-01` value in the `anthropic-beta` header. The system prompt and the tools list both differ from when this block was created."
	for msg, want := range map[string]bool{
		real: true,
		"Provider returned error: " + real + " (HTTP 400)":               true,
		"messages.1.content.0: Invalid `signature` in `thinking` block.": true,
		"Your credit balance is too low":                                 false,
		"prompt is too long: 250000 tokens > 200000 maximum":             false,
	} {
		if got := llm.ThinkingRefused(&llm.Error{Code: llm.CodeRequest, Status: 400, Msg: msg}); got != want {
			t.Errorf("%q: %v", msg, got)
		}
	}
	if llm.ThinkingRefused(&llm.Error{Code: llm.CodeRate, Msg: real}) || llm.ThinkingRefused(errors.New(real)) {
		t.Error("only a refused request counts")
	}
}

// An answer that was nothing but reasoning is left out whole: an empty message would be refused.
func TestStripThinkingDropsEmptyAnswers(t *testing.T) {
	in := `{"v":2,"format":"anthropic","system":[{"type":"text","text":"s"}],"messages":[{"role":"user","content":[{"type":"text","text":"a"}]},{"role":"assistant","content":[{"type":"thinking","thinking":"","signature":"x"}]},{"role":"user","content":[{"type":"text","text":"b"}]},{"role":"assistant","content":[{"type":"redacted_thinking","data":"y"},{"type":"text","text":"c","citations":[{"k":1}]}]}]}`
	out, n, err := llm.StripThinking([]byte(in))
	if err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if s := string(out); strings.Contains(s, "thinking") || strings.Count(s, `"role"`) != 3 || !strings.Contains(s, `"citations":[{"k":1}]`) || !strings.Contains(s, `"system":[{"type":"text","text":"s"}]`) {
		t.Errorf("stripped: %s", s)
	}
	if _, _, err := llm.StripThinking([]byte("{")); !errors.Is(err, llm.ErrTranscript) {
		t.Errorf("rubbish: %v", err)
	}
}

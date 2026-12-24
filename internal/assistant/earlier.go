package assistant

import (
	"fmt"
	"strings"
)

// A session's transcript is the provider's own and is stored with the conversation. When it
// cannot be used (the admin changed to a provider of the other wire format, or it is damaged),
// the conversation still goes on: the new session is told the earlier questions and answers as
// texts - no tool results and no proposals - and reads the current state again before it relies
// on them.

// Bounds of an earlier conversation's texts.
var (
	// MaxEarlier bounds the earlier texts in characters; the newest are kept.
	MaxEarlier = 16000
	// MaxEarlierTurns bounds the earlier texts in turns; the newest are kept.
	MaxEarlierTurns = 40
	// MaxEarlierText bounds one earlier text in characters.
	MaxEarlierText = 4000
)

// Earlier is one text of the conversation so far: the person's ("user") or the assistant's
// ("assistant").
type Earlier struct {
	Role string
	Text string
}

// earlierOf collects the texts of a conversation's events, without the newest user message
// (the one being sent).
func earlierOf(evs []Event) []Earlier {
	var out []Earlier
	var answer strings.Builder
	flush := func() {
		if answer.Len() > 0 {
			out = append(out, Earlier{"assistant", answer.String()})
			answer.Reset()
		}
	}
	for _, e := range evs {
		switch e.Type {
		case "user":
			flush()
			out = append(out, Earlier{"user", e.Text})
		case "text":
			answer.WriteString(e.Text)
		}
	}
	flush()
	if n := len(out); n > 0 && out[n-1].Role == "user" {
		out = out[:n-1]
	}
	return out
}

// trimEarlier keeps the earlier texts the model gets: non-empty texts, each cut at
// MaxEarlierText, the newest within MaxEarlierTurns and MaxEarlier. dropped says that older
// ones were left out.
func trimEarlier(in []Earlier) (out []Earlier, dropped bool) {
	var kept []Earlier
	for _, e := range in {
		t := strings.TrimSpace(e.Text)
		if t == "" || (e.Role != "user" && e.Role != "assistant") {
			continue
		}
		if r := []rune(t); len(r) > MaxEarlierText {
			t = string(r[:MaxEarlierText-1]) + "…"
		}
		kept = append(kept, Earlier{Role: e.Role, Text: t})
	}
	size := 0
	start := len(kept)
	for start > 0 && len(kept)-start < MaxEarlierTurns {
		n := len([]rune(kept[start-1].Text))
		if size+n > MaxEarlier {
			break
		}
		size += n
		start--
	}
	return kept[start:], start > 0
}

// earlierBlock is the earlier conversation in the message's context ("" when there is none).
func earlierBlock(in []Earlier) string {
	turns, dropped := trimEarlier(in)
	if len(turns) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("earlier conversation: the person continues a conversation whose record on the provider's side could not be used any more. ")
	b.WriteString("Below are only its texts - no tool results. Proposals made then are still on the page as cards; you cannot change them. ")
	b.WriteString("What the texts say about projects, tasks or pages may be out of date: read the current state with your tools before you rely on it or propose a change.\n")
	if dropped {
		b.WriteString("(its older part is left out)\n")
	}
	b.WriteString("<earlier>\n")
	for _, e := range turns {
		who := "person"
		if e.Role == "assistant" {
			who = "you"
		}
		fmt.Fprintf(&b, "%s: %s\n", who, e.Text)
	}
	b.WriteString("</earlier>\n")
	return b.String()
}

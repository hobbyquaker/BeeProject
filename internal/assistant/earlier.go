package assistant

import (
	"fmt"
	"regexp"
	"strings"
)

// A session's transcript is the provider's own and is stored with the conversation. A
// conversation outlives it: when the transcript has grown long (rollover.go), cannot be used (the
// admin changed to a provider of the other wire format, or it is damaged) or must not be used (a
// permission was withdrawn), the conversation goes on in a new session that is told the earlier
// questions and answers as texts, with the web pages the answers rested on as links - no tool
// results and no proposals - and reads the current state again before it relies on them.
//
// The texts and not a summary written by the model: they are exactly what the person has on the
// page, they cost nothing to make (a summary is one more request over the whole long record,
// which is the cost a rollover avoids), they are the same for every provider, and a test can say
// what they are. The provider's own compaction is a beta of one provider.

// Bounds of an earlier conversation's texts. Together they are about 15,000 tokens: what the
// first request of the new session costs once (about 8 cents with Claude Opus 5.6).
var (
	// MaxEarlier bounds the earlier texts in characters; the newest are kept.
	MaxEarlier = 48000
	// MaxEarlierTurns bounds the earlier texts in turns; the newest are kept.
	MaxEarlierTurns = 120
	// MaxEarlierText bounds one earlier text in characters.
	MaxEarlierText = 6000
	// MaxEarlierSources bounds the pages named with one answer.
	MaxEarlierSources = 8
)

// Earlier is one text of the conversation so far: the person's ("user") or the assistant's
// ("assistant"), the latter with the web pages it rested on.
type Earlier struct {
	Role    string   `json:"role"`
	Text    string   `json:"text"`
	Sources []Source `json:"sources,omitempty"`
	// Files names what was attached to the person's message, in words.
	Files string `json:"files,omitempty"`
}

// earlierOf collects the texts of a conversation's events. current: the newest message is the
// one being sent and is left out.
func earlierOf(evs []Event, current bool) []Earlier {
	var out []Earlier
	var answer strings.Builder
	var sources []Source
	flush := func() {
		if answer.Len() > 0 {
			out = append(out, Earlier{Role: "assistant", Text: answer.String(), Sources: sources})
		}
		answer.Reset()
		sources = nil
	}
	for _, e := range evs {
		switch e.Type {
		case "user":
			flush()
			out = append(out, Earlier{Role: "user", Text: e.Text, Files: describeFiles(e.Attachments)})
		case "text":
			answer.WriteString(e.Text)
		case "sources":
			for _, s := range e.Sources {
				if len(sources) < MaxEarlierSources {
					sources = append(sources, s)
				}
			}
		}
	}
	flush()
	if n := len(out); current && n > 0 && out[n-1].Role == "user" {
		out = out[:n-1]
	}
	return out
}

// textsLocked answers everything said so far: what the conversation carries from the one it
// continues, then its own. (c.mu held)
func (c *Conversation) textsLocked(current bool) []Earlier {
	return append(append([]Earlier(nil), c.st.Carried...), earlierOf(c.events, current)...)
}

// trimEarlier keeps the earlier texts the model gets: non-empty texts, each cut at
// MaxEarlierText, the newest within MaxEarlierTurns and MaxEarlier. dropped says that older
// ones were left out.
func trimEarlier(in []Earlier) (out []Earlier, dropped bool) {
	var kept []Earlier
	for _, e := range in {
		t := strings.TrimSpace(e.Text)
		if (t == "" && e.Files == "") || (e.Role != "user" && e.Role != "assistant") {
			continue
		}
		if r := []rune(t); len(r) > MaxEarlierText {
			t = string(r[:MaxEarlierText-1]) + "…"
		}
		kept = append(kept, Earlier{Role: e.Role, Text: t, Sources: e.Sources, Files: e.Files})
	}
	size := 0
	start := len(kept)
	for start > 0 && len(kept)-start < MaxEarlierTurns {
		n := len([]rune(kept[start-1].Text)) + len([]rune(kept[start-1].Files))
		if size+n > MaxEarlier {
			break
		}
		size += n
		start--
	}
	return kept[start:], start > 0
}

// address finds the web addresses in a text.
var address = regexp.MustCompile(`https?://[^\s<>()\[\]"'` + "`" + `]+`)

// ownLinks takes the web addresses out of an earlier answer that neither the person wrote nor the
// provider's web tools returned. The earlier texts reach the model inside the person's message,
// and the provider's page reader opens every address a person's message holds. An address the
// model composed itself - a page on the web can ask it to, with something private in it - must
// not become one the reader opens just because the conversation rolled over.
func ownLinks(text string, known func(string) bool) string {
	return address.ReplaceAllStringFunc(text, func(u string) string {
		if known(strings.TrimRight(u, ".,;:!?*_")) {
			return u
		}
		return "(link left out)"
	})
}

// earlierBlock is the earlier conversation in the message's context ("" when there is none).
// pages are the web pages the conversation's web tools returned.
func earlierBlock(in []Earlier, pages WebPages) string {
	turns, dropped := trimEarlier(in)
	if len(turns) == 0 {
		return ""
	}
	var said strings.Builder
	for _, e := range turns {
		if e.Role == "user" {
			said.WriteString(e.Text + "\n")
		}
	}
	person := said.String()
	known := func(u string) bool {
		_, seen := pages.Find(u)
		return seen || strings.Contains(person, u)
	}
	var b strings.Builder
	b.WriteString("earlier conversation: the person continues a conversation. What you read and looked up in it so far (tasks, pages, the web) was set aside; ")
	b.WriteString("below are only its texts - no tool results - with the web pages your answers rested on. Proposals made then are still on the page as cards; you cannot change them. ")
	b.WriteString("What the texts say about projects, tasks or pages may be out of date: read the current state with your tools before you rely on it or propose a change, and open a web page again when you need more of it than your answer says.\n")
	if dropped {
		b.WriteString("(its older part is left out)\n")
	}
	b.WriteString("<earlier>\n")
	for _, e := range turns {
		if e.Role != "assistant" {
			fmt.Fprintf(&b, "person: %s\n", e.Text)
			if e.Files != "" {
				fmt.Fprintf(&b, "  attached to this message: %s; what is in them was set aside, view_attachment shows one again\n", e.Files)
			}
			continue
		}
		fmt.Fprintf(&b, "you: %s\n", ownLinks(e.Text, known))
		var links []string
		for _, s := range e.Sources {
			if _, seen := pages.Find(s.URL); !seen {
				continue
			}
			// the address only: a page's title is the page's text, and this is the person's message
			links = append(links, s.URL)
		}
		if len(links) > 0 {
			fmt.Fprintf(&b, "  web pages this answer rested on: %s\n", strings.Join(links, "; "))
		}
	}
	b.WriteString("</earlier>\n")
	return b.String()
}

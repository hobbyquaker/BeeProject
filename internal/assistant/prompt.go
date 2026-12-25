package assistant

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// The prompt: a static part, the same bytes for every conversation of everybody (the provider
// caches it), and a dynamic part (who asks, their projects, what the instance allows, the
// instructions and the memory notes). Both are rendered once, when a conversation's session is
// declared, and stay as they are for as long as its transcript lives (declared.go, B-18): the
// provider binds the model's reasoning to them. What changes afterwards - and what the person
// looks at - goes with a message, so the conversation is only ever appended to.

//go:embed prompts/system.md
var systemPrompt string

// Static answers the static prompt.
func Static() string { return systemPrompt }

// MaxContextText bounds a text the context of a message carries (the open task, the open wiki
// page), in bytes.
const MaxContextText = 8 << 10

// fact is one thing the dynamic prompt says. Each can change while a conversation lives; the
// conversation is then told with its next message (changes), because its prompt is fixed.
type fact struct {
	key string
	// head is a heading the prompt puts before the fact
	head string
	text string
	// gone is what to tell when the fact was there and is not any more
	gone string
	// fixed: not told again within a conversation. The notes: a new note counts from the next
	// conversation (the design), and the one that wrote it knows it.
	fixed bool
}

// facts answers what a session's part of the system prompt says, now.
func (a *Assistant) facts(ctx context.Context, t *turn) []fact {
	if t.facts != nil {
		return t.facts
	}
	var out []fact
	var me struct {
		Name string `json:"name"`
	}
	person := ""
	if err := t.get(ctx, "/me", &me); err == nil && me.Name != "" {
		person = fmt.Sprintf("You talk to %s.\n", me.Name)
	}
	out = append(out, fact{key: "person", head: "# This conversation\n\n", text: person})
	var b strings.Builder
	if list, err := t.myProjects(ctx); err == nil {
		if len(list) == 0 {
			b.WriteString("They are in no project yet.\n")
		} else {
			b.WriteString("Their projects (key, name, their role):\n")
			for _, p := range list {
				arch := ""
				if p.Archived {
					arch = ", archived"
				}
				fmt.Fprintf(&b, "- %s %q, %s%s\n", p.Key, p.Name, p.Role, arch)
			}
		}
	}
	out = append(out, fact{key: "projects", text: b.String()})
	write := ""
	switch {
	case a.o.Applier == nil || t.access.Write == WriteOff || (t.access.Write != WriteAsk && t.access.Write != WriteAlways):
		write = "Write access is off: you have no tool to propose changes. When asked to change something, say that an admin switched changes by the assistant off, and describe what the person can do themselves.\n"
	case t.access.Write == WriteAlways:
		write = fmt.Sprintf("Write access is \"always\": a proposal that passes its checks is applied at once and shown as an applied card with Undo. It still waits for the person when it has more than %d operations, touches a wiki page, or once this conversation has used the web. The tool's answer says which happened.\n", MaxAutoItems)
	default:
		write = "Write access is \"with confirmation\": every proposal is a card the person applies or discards.\n"
	}
	out = append(out, fact{key: "write", head: "\n# What this instance allows\n\n", text: write})
	wiki := "Wiki access is off: you cannot read or change the wiki, and search finds no wiki pages. Say so when a question needs it.\n"
	if t.access.Wiki {
		wiki = "The wiki may be read (wiki tools) and wiki pages may be proposed.\n"
	}
	out = append(out, fact{key: "wiki", text: wiki})
	web := "Web research is not available: you cannot search the web or open addresses. Say so when a question needs it, and when the person wants a service provider added or completed.\n"
	if t.web {
		web = "Web research is on: the provider's web search and page reading are available to you. Use them to complete a service provider the person wants added.\n"
	}
	out = append(out, fact{key: "web", text: web})
	household := fact{key: "household", gone: "The household's instructions were removed: there are none any more.\n"}
	if ins := strings.TrimSpace(t.access.SharedInstructions); ins != "" {
		household.text = "\n# The household's instructions (set by an admin, for everybody)\n\n" + ins + "\n"
	}
	own := fact{key: "own", gone: "This person removed their own instructions: there are none any more.\n"}
	if ins := strings.TrimSpace(t.settings.Instructions); ins != "" {
		own.text = "\n# This person's own instructions\n\n" + ins + "\n"
	}
	out = append(out, household, own, fact{key: "notes", head: "\n# Memory notes\n\n", text: a.notesPrompt(ctx, t), fixed: true})
	t.facts = out
	return out
}

// dynamic answers a session's part of the system prompt.
func (a *Assistant) dynamic(ctx context.Context, t *turn) string {
	var b strings.Builder
	for _, f := range a.facts(ctx, t) {
		b.WriteString(f.head)
		b.WriteString(f.text)
	}
	return b.String()
}

func (a *Assistant) system(ctx context.Context, t *turn) llm.System {
	return llm.System{Static: Static() + a.buildMark(), Dynamic: a.dynamic(ctx, t)}
}

// SetBuildMark plays another build of BeeProject, for tests: the static prompt and every tool's
// description get the mark appended, as a deploy with a reworded prompt and tools would change
// them. Conversations declared before keep what they have.
func (a *Assistant) SetBuildMark(mark string) { a.mark.Store(&mark) }

func (a *Assistant) buildMark() string {
	if m := a.mark.Load(); m != nil {
		return *m
	}
	return ""
}

// defs answers the definitions of a turn's tools as a new session declares them.
func (a *Assistant) defs(t *turn) []llm.Tool {
	out := toolDefs(t.tools)
	if m := a.buildMark(); m != "" {
		for i := range out {
			out[i].Description += m
		}
	}
	return out
}

// Prompt answers the assembled system prompt a new conversation of the user would get (the
// debug route).
func (a *Assistant) Prompt(ctx context.Context, userID int64, language string) (string, error) {
	us, err := a.o.Store.AssistantUserSettings(ctx, a.o.Store.DB(), userID)
	if err != nil {
		return "", err
	}
	t := &turn{a: a, c: &Conversation{UserID: userID}, userID: userID, lang: langOf(language), access: a.o.Instance.Access(), settings: us}
	if _, cfg, ok := a.o.Instance.Provider(""); ok {
		t.web = cfg.Web != nil
	}
	p := a.system(ctx, t)
	return p.Static + "\n\n---\n\n" + p.Dynamic, nil
}

// outgoing is the person's message as the model gets it: the text, and before it a context
// block with what they are looking at and what the app has to say. It is put together once per
// turn; render gives its two forms.
type outgoing struct {
	// head: the date, the language, the open page, project, task, wiki page, the unsaved text
	head string
	// lost: the message of a turn a restart cut off
	lost string
	// changes: what differs from the session's system prompt by now
	changes string
	// notices: what the person did with proposals and notes since the last answer
	notices string
	text    string
}

// render answers the message. earlier is the conversation so far as texts, for a session that
// starts without a transcript ("" otherwise): such a session's prompt is of now, so it needs no
// changes, and the lost message is among the earlier texts.
func (m outgoing) render(earlier string) string {
	var b strings.Builder
	b.WriteString("<context>\n")
	b.WriteString(m.head)
	if earlier != "" {
		b.WriteString(earlier)
	} else {
		b.WriteString(m.lost)
		b.WriteString(m.changes)
	}
	b.WriteString(m.notices)
	b.WriteString("</context>\n\n")
	b.WriteString(cmp.Or(m.text, "(The person wrote nothing and only attached the files.)"))
	return b.String()
}

// compose puts the person's message together. Everything in the context block is read as the
// person, now: a project they left meanwhile is simply not there.
func (a *Assistant) compose(ctx context.Context, t *turn, text string, cx Context) outgoing {
	c := t.c
	var b strings.Builder
	now := a.o.Now()
	fmt.Fprintf(&b, "today: %s (%s)\n", now.Format("2006-01-02"), now.Weekday())
	fmt.Fprintf(&b, "page language: %s\n", map[string]string{"de": "German", "en": "English"}[t.lang])
	if cx.Path != "" {
		fmt.Fprintf(&b, "open page: %s\n", oneLine(cx.Path, 200))
	}
	if cx.Project != "" {
		if p, err := t.project(ctx, cx.Project); err == nil {
			view := ""
			if cx.View != "" {
				view = ", view " + oneLine(cx.View, 30)
			}
			fmt.Fprintf(&b, "open project: %s %q (this person's role: %s)%s\n", p.Key, p.Name, p.Role, view)
		}
	}
	if cx.Task != "" {
		if raw, s, err := t.taskByRef(ctx, cx.Task); err == nil {
			t.sawData()
			fmt.Fprintf(&b, "open task %s:\n%s\n", s.Ref, indent(cutBytes(render(raw, "updated_at"), MaxContextText, "get_tasks reads it in full")))
		}
	}
	if cx.WikiPage != "" && t.access.Wiki {
		var raw json.RawMessage
		if err := t.get(ctx, "/wiki/pages/"+wikiPathEscape(cx.WikiPage), &raw); err == nil {
			t.sawData()
			fmt.Fprintf(&b, "open wiki page:\n%s\n", indent(cutBytes(render(raw, "updated_at"), MaxContextText, "wiki_page reads it in full")))
		}
	}
	if d := cx.Draft; d != nil && strings.TrimSpace(d.Text) != "" && (d.Kind != "wiki_page" || t.access.Wiki) {
		fmt.Fprintf(&b, "unsaved text in the editor (%s; what the person is writing now, not saved):\n%s\n", oneLine(d.Kind, 40), indent(d.Text))
	}
	attached := describeFiles(viewFiles(t.files))
	if attached != "" {
		fmt.Fprintf(&b, "attached to this message: %s. They stand before this text in this order (one that was attached before stands further up)\n", attached)
	}
	m := outgoing{head: b.String(), text: text, changes: a.changes(ctx, t)}
	c.mu.Lock()
	notices, lost, lostFiles := c.st.Notices, c.st.Lost, c.st.LostFiles
	c.st.Notices = nil
	c.mu.Unlock()
	if (lost != "" && lost != text) || (lostFiles != "" && lostFiles != attached) {
		m.lost = fmt.Sprintf("the server restarted while you were answering the person's previous message, which you may not have seen: %q", oneLine(lost, 2000))
		if lostFiles != "" {
			m.lost += fmt.Sprintf(", with the attached files %s (view_attachment shows one)", lostFiles)
		}
		m.lost += "\n"
	}
	if len(notices) > 0 {
		m.notices = fmt.Sprintf("since your last answer: %s\n", strings.Join(notices, "; "))
	}
	return m
}

// earlier answers the conversation so far as texts for a session that starts without a
// transcript ("" when there is nothing to tell, and for a session that has its transcript).
func (c *Conversation) earlier() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.rebuild {
		return ""
	}
	return earlierBlock(c.textsLocked(true), c.st.Pages)
}

func oneLine(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit-1]) + "…"
	}
	return s
}

// noticeLocked keeps something the person did for the model's next message. (c.mu held)
func (c *Conversation) noticeLocked(format string, args ...any) {
	c.st.Notices = append(c.st.Notices, fmt.Sprintf(format, args...))
	if len(c.st.Notices) > 40 {
		c.st.Notices = c.st.Notices[len(c.st.Notices)-40:]
	}
}

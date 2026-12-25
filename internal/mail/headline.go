package mail

import (
	"context"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Headlines is news in the few words of a phone's lock screen (internal/push): what the subject
// of a mail would say, never the text of a comment or a description.
type Headlines struct {
	Subject string // of the mail about all of it
	Tasks   []Headline
}

// Headline is the news about one task.
type Headline struct {
	Ref   string
	Title string // "Parent: Title" for a subtask
	Text  string // the first thing that happened, and how much more did
	URL   string
}

// Headlines words notifications, oldest first, for their reader; the task with the oldest news
// comes first. nil if nothing is left to say.
func (s *Service) Headlines(ctx context.Context, q store.Queryer, st *store.Settings, items []store.MailItem) (*Headlines, error) {
	view, err := s.newsView(ctx, q, st, items)
	if err != nil || view == nil {
		return nil, err
	}
	l := langOf(st.Locale)
	h := &Headlines{Subject: view.Subject}
	byRef := map[string]TaskView{}
	for _, p := range view.Projects {
		for _, t := range p.Tasks {
			byRef[t.Ref] = t
		}
	}
	tasks, err := s.store.MailTasks(ctx, q, taskIDs(items))
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		ref := tasks[it.TaskID].Ref
		t, ok := byRef[ref]
		if !ok {
			continue
		}
		delete(byRef, ref)
		text := strings.TrimRight(t.Lines[0].Text, ".:")
		if more := len(t.Lines) - 1 + t.Cut; more > 0 {
			text += " (" + l.n("bundle.more.lines", more) + ")"
		}
		h.Tasks = append(h.Tasks, Headline{Ref: t.Ref, Title: t.Name(), Text: text, URL: t.URL})
	}
	return h, nil
}

func taskIDs(items []store.MailItem) []int64 {
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.TaskID
	}
	return ids
}

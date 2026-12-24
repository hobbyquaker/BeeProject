package wiki

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"

	"github.com/hobbyquaker/BeeProject/internal/store"
)

// indexFormat is stored with the indexed commit. Raise it when the content of the index
// changes for the same repository; the next start then rebuilds it.
const indexFormat = "1:"

// syncIndex brings the index up to the head of the branch: commit by commit from where it is,
// or from the first one if it does not lead there. The caller holds s.mu.
func (s *Service) syncIndex(ctx context.Context) error {
	head, err := s.repo.head()
	if err != nil {
		return err
	}
	indexed, err := s.store.WikiHead(ctx, s.store.DB())
	if err != nil {
		return fmt.Errorf("wiki index: %w", err)
	}
	if indexed == indexFormat+head.String() {
		return nil
	}
	var commits []commitInfo // newest first
	at := head
	for !at.IsZero() && indexFormat+at.String() != indexed {
		c, err := s.repo.commitInfo(at)
		if err != nil {
			return err
		}
		commits = append(commits, c)
		at = c.parent
	}
	rebuild := at.IsZero()
	if rebuild {
		s.log.Info("building the wiki index from the repository", "commits", len(commits))
	}
	err = s.store.Tx(ctx, func(tx *store.Tx) error {
		if rebuild {
			if err := s.store.ClearWikiIndex(ctx, tx); err != nil {
				return err
			}
		}
		before, err := s.store.WikiPagePaths(ctx, tx)
		if err != nil {
			return err
		}
		ids := make(map[string]int64, len(before))
		for p, id := range before {
			ids[p] = id
		}
		for i := len(commits) - 1; i >= 0; i-- {
			if err := s.indexCommit(ctx, tx, commits[i], ids); err != nil {
				return fmt.Errorf("commit %s: %w", commits[i].hash, err)
			}
		}
		if err := s.indexContent(ctx, tx, head, before, ids); err != nil {
			return err
		}
		return s.store.SetWikiHead(ctx, tx, indexFormat+head.String())
	})
	if err != nil {
		return fmt.Errorf("wiki index: %w", err)
	}
	return nil
}

// indexCommit records a commit and what it did to each page. ids (path → page) is kept current.
func (s *Service) indexCommit(ctx context.Context, tx *store.Tx, c commitInfo, ids map[string]int64) error {
	msg := parseMessage(c.message)
	seq, err := s.store.AddWikiRevision(ctx, tx, store.WikiRevision{
		Revision: c.hash.String(), Message: msg.subject, Automatic: msg.automatic,
		AuthorName: c.author.Name, CreatedAt: store.TimeOf(c.when),
	}, c.author.Email)
	if err != nil {
		return err
	}
	diff, err := s.repo.diff(c.parent, c.hash)
	if err != nil {
		return err
	}
	var changes []store.WikiChange
	done := map[string]bool{} // paths that are explained
	title := func(p string, f file) (string, error) {
		content, err := s.repo.blob(f.hash)
		t, _ := parseFile(content, p)
		return t, err
	}
	names := make([]string, 0, len(diff))
	for name := range diff {
		if _, ok := pageOf(name); ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	structural := false // more than an edit of single pages
	for _, name := range names {
		p, _ := pageOf(name)
		d := diff[name]
		if d.old == nil || d.new == nil {
			structural = true
		}
		if d.old == nil || d.new != nil {
			continue
		}
		for _, m := range msg.moved {
			to := name // the file it has become
			if inSubtree(p, m.from) {
				to = m.to + strings.TrimPrefix(p, m.from) + ".md"
			}
			if target := diff[to]; to != name && target.new != nil && target.old == nil && !done[to] {
				np := strings.TrimSuffix(to, ".md")
				t, err := title(np, *target.new)
				if err != nil {
					return err
				}
				changes = append(changes, store.WikiChange{PageID: ids[p], Path: np, OldPath: &p, Title: t,
					Change: store.WikiMoved, Implied: p != m.from})
				done[name], done[to] = true, true
				break
			}
		}
	}
	for _, name := range names {
		if done[name] {
			continue
		}
		p, _ := pageOf(name)
		d := diff[name]
		ch := store.WikiChange{Path: p, PageID: ids[p]}
		switch {
		case d.new == nil:
			ch.Change = store.WikiDeleted
			for up := dirOf(p); up != "" && !ch.Implied; up = dirOf(up) {
				o := diff[up+".md"]
				ch.Implied = o.old != nil && o.new == nil
			}
			ch.Title, err = title(p, *d.old)
		case d.old == nil:
			ch.Change = store.WikiAdded
			ch.PageID = 0
			for _, m := range msg.restored {
				if !inSubtree(p, m.to) {
					continue
				}
				if from, ferr := s.store.WikiRevision(ctx, tx, m.revision); ferr == nil {
					id, _, ferr := s.store.WikiPageIDAt(ctx, tx, m.from+strings.TrimPrefix(p, m.to), from.Seq)
					if ferr == nil && !live(ids, id) {
						ch.PageID, ch.Implied = id, p != m.to
					}
				}
			}
			ch.Title, err = title(p, *d.new)
		default:
			ch.Change, ch.Implied = store.WikiChanged, structural
			ch.Title, err = title(p, *d.new)
		}
		if err != nil {
			return err
		}
		changes = append(changes, ch)
	}
	for _, ch := range changes { // first everything that leaves a path, then what arrives
		if ch.OldPath != nil {
			delete(ids, *ch.OldPath)
		} else if ch.Change == store.WikiDeleted {
			delete(ids, ch.Path)
		}
	}
	for _, ch := range changes {
		ch.Seq = seq
		id, err := s.store.AddWikiChange(ctx, tx, ch)
		if err != nil {
			return err
		}
		if ch.Change != store.WikiDeleted {
			ids[ch.Path] = id
		}
	}
	return nil
}

func live(ids map[string]int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

// indexContent makes paths, order and content of the pages those of the head.
func (s *Service) indexContent(ctx context.Context, tx *store.Tx, head plumbing.Hash, before, ids map[string]int64) error {
	files, err := s.repo.snapshotAt(head)
	if err != nil {
		return err
	}
	order, err := s.treeOrder(files)
	if err != nil {
		return err
	}
	blobs, err := s.store.WikiPageBlobs(ctx, tx)
	if err != nil {
		return err
	}
	if err := s.store.SetWikiPaths(ctx, tx, order, ids); err != nil {
		return err
	}
	for _, p := range order {
		id, f := ids[p], files[p+".md"]
		// The indexed text has absolute links, so it depends on the path, too.
		if before[p] == id && blobs[id] == f.hash.String() {
			continue
		}
		title, body, err := s.readPage(files, p)
		if err != nil {
			return err
		}
		if err := s.store.SetWikiContent(ctx, tx, id, store.WikiContent{
			Title: title, Body: body, Plain: plainText(body), Blob: f.hash.String(), Links: linkedPages(body),
		}); err != nil {
			return err
		}
	}
	return nil
}

// readPage returns title and text (in the API's form) of a page.
func (s *Service) readPage(files snapshot, p string) (title, body string, err error) {
	content, err := s.repo.blob(files[p+".md"].hash)
	if err != nil {
		return "", "", err
	}
	title, body = parseFile(content, p)
	return title, fromFile(body, p), nil
}

// treeOrder lists all pages depth first, siblings in the order of the order files.
func (s *Service) treeOrder(files snapshot) ([]string, error) {
	children := map[string][]string{}
	for _, p := range files.pages() {
		up := parentPage(p, files.hasPage)
		children[up] = append(children[up], strings.TrimPrefix(p[len(up):], "/"))
	}
	var out []string
	var walk func(parent string) error
	walk = func(parent string) error {
		order, err := s.orderOf(files, parent)
		if err != nil {
			return err
		}
		for _, name := range arrange(children[parent], order) {
			out = append(out, join(parent, name))
			if err := walk(join(parent, name)); err != nil {
				return err
			}
		}
		return nil
	}
	return out, walk("")
}

func (s *Service) orderOf(files snapshot, parent string) (string, error) {
	f, ok := files[join(parent, orderFile)]
	if !ok {
		return "", nil
	}
	content, err := s.repo.blob(f.hash)
	return string(content), err
}

// fileDiff is a file that differs between two commits; nil where it does not exist.
type fileDiff struct{ old, new *file }

// diff compares two commits (from may be zero: nothing).
func (r *repo) diff(from, to plumbing.Hash) (map[string]fileDiff, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tree := func(commit plumbing.Hash) (plumbing.Hash, error) {
		if commit.IsZero() {
			return plumbing.ZeroHash, nil
		}
		c, err := r.git.CommitObject(commit)
		if err != nil {
			return plumbing.ZeroHash, fmt.Errorf("wiki commit %s: %w", commit, err)
		}
		return c.TreeHash, nil
	}
	a, err := tree(from)
	if err != nil {
		return nil, err
	}
	b, err := tree(to)
	if err != nil {
		return nil, err
	}
	out := map[string]fileDiff{}
	return out, r.diffTrees(a, b, "", out)
}

func (r *repo) diffTrees(a, b plumbing.Hash, prefix string, out map[string]fileDiff) error {
	if a == b {
		return nil
	}
	list := func(h plumbing.Hash) (map[string]file, error) {
		m := map[string]file{}
		if h.IsZero() {
			return m, nil
		}
		t, err := r.git.TreeObject(h)
		if err != nil {
			return nil, fmt.Errorf("wiki object %s: %w", h, err)
		}
		for _, e := range t.Entries {
			m[e.Name] = file{e.Hash, e.Mode}
		}
		return m, nil
	}
	old, err := list(a)
	if err != nil {
		return err
	}
	new, err := list(b)
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for n := range old {
		names[n] = true
	}
	for n := range new {
		names[n] = true
	}
	for n := range names {
		o, inOld := old[n]
		w, inNew := new[n]
		if o == w {
			continue
		}
		var oldDir, newDir plumbing.Hash
		var d fileDiff
		if inOld && o.mode == filemode.Dir {
			oldDir = o.hash
		} else if inOld {
			d.old = &o
		}
		if inNew && w.mode == filemode.Dir {
			newDir = w.hash
		} else if inNew {
			d.new = &w
		}
		if d.old != nil || d.new != nil {
			out[prefix+n] = d
		}
		if err := r.diffTrees(oldDir, newDir, prefix+n+"/", out); err != nil {
			return err
		}
	}
	return nil
}

// The commit message: the first line is for humans. If the user wrote it, what happened follows
// as a sentence of its own. Last come the lines that let the history follow a page:
//
//	Moved: haus/heizung -> technik/heizung
//	Restored: haus/heizung -> haus/heizung from <commit>
type message struct {
	subject   string
	automatic bool
	moved     []pathMove
	restored  []pathMove
}

type pathMove struct {
	from, to string
	revision string // Restored only: the commit whose content came back
}

func (m message) String() string {
	var b strings.Builder
	b.WriteString(m.subject + "\n")
	if len(m.moved)+len(m.restored) > 0 {
		b.WriteString("\n")
	}
	for _, v := range m.moved {
		fmt.Fprintf(&b, "Moved: %s -> %s\n", v.from, v.to)
	}
	for _, v := range m.restored {
		fmt.Fprintf(&b, "Restored: %s -> %s from %s\n", v.from, v.to, v.revision)
	}
	return b.String()
}

// newMessage puts the user's words, if any, in front of the description of the change.
func newMessage(users, description string) message {
	if users = NormalizeTitle(users); users == "" || users == description {
		return message{subject: description, automatic: true}
	}
	return message{subject: users + "\n\n" + description}
}

var (
	movedLine    = regexp.MustCompile(`^Moved: (\S+) -> (\S+)$`)
	restoredLine = regexp.MustCompile(`^Restored: (\S+) -> (\S+) from ([0-9a-f]{40})$`)
)

func parseMessage(text string) message {
	subject, rest, _ := strings.Cut(strings.TrimSpace(text), "\n")
	m := message{subject: subject, automatic: true}
	for _, line := range strings.Split(rest, "\n") {
		if v := movedLine.FindStringSubmatch(line); v != nil {
			m.moved = append(m.moved, pathMove{from: v[1], to: v[2]})
		} else if v := restoredLine.FindStringSubmatch(line); v != nil {
			m.restored = append(m.restored, pathMove{from: v[1], to: v[2], revision: v[3]})
		} else if strings.TrimSpace(line) != "" {
			m.automatic = false
		}
	}
	return m
}

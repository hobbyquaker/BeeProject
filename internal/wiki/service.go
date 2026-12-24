package wiki

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/go-git/go-git/v5/plumbing"

	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Service is the wiki. Changes run one at a time.
type Service struct {
	dir     string
	baseURL string
	store   *store.Store
	log     *slog.Logger
	mirror  *Mirror

	mu      sync.Mutex  // held by changes and while the index is brought up to date
	repo    *repo       // nil until the first use
	current atomic.Bool // the repository is open and the index matches it
}

// New returns the wiki in the directory dir. Nothing happens on disk before the first use, or
// Start. baseURL is the public URL of the application, whose links are recognized in texts.
func New(dir, baseURL string, st *store.Store, log *slog.Logger, remote Remote) *Service {
	return &Service{dir: dir, baseURL: strings.TrimRight(baseURL, "/"), store: st, log: log, mirror: newMirror(dir, remote, log)}
}

// Start opens the wiki and runs the mirror until ctx is cancelled.
func (s *Service) Start(ctx context.Context) {
	go func() {
		if err := s.ready(ctx); err != nil && ctx.Err() == nil {
			// Not fatal: the rest of the application works, and every use of the wiki tries again.
			s.log.Error("the wiki is not available", "err", err)
		}
		s.mirror.run(ctx)
	}()
}

// Mirror returns the state of the mirror.
func (s *Service) Mirror() MirrorStatus { return s.mirror.Status() }

// author is a user as the wiki records them.
func author(u *store.User) Author {
	a := Author{Name: u.Name, Email: u.Email}
	if signatureText(a.Email, "") == "" {
		a.Email = fmt.Sprintf("user-%d@%s", u.ID, store.WikiSystemEmailDomain)
	}
	return a
}

// InputError is a problem with a value of the request.
type InputError struct{ Field, Message string }

func (e *InputError) Error() string { return e.Field + ": " + e.Message }

// ConflictError says that a page was changed (or deleted: Current is nil) in a way that the new
// text cannot be combined with.
type ConflictError struct{ Current *store.WikiPage }

func (e *ConflictError) Error() string { return "the page was changed in the meantime" }

// ready opens the repository and updates the index if that is necessary.
func (s *Service) ready(ctx context.Context) error {
	if s.current.Load() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readyLocked(ctx)
}

func (s *Service) readyLocked(ctx context.Context) error {
	if s.current.Load() {
		return nil
	}
	if s.repo == nil {
		r, err := openRepo(s.dir, map[string][]byte{
			welcomePath + ".md": renderFile(welcomeTitle, welcomeText),
			orderFile:           []byte(welcomePath + "\n"),
		}, "Create the wiki\n")
		if err != nil {
			return err
		}
		s.repo = r
	}
	if err := s.syncIndex(ctx); err != nil {
		return err
	}
	s.current.Store(true)
	return nil
}

// ---- Reading ----

// Tree returns the page tree.
func (s *Service) Tree(ctx context.Context) ([]*store.WikiNode, error) {
	if err := s.ready(ctx); err != nil {
		return nil, err
	}
	return s.store.WikiTree(ctx, s.store.DB())
}

// Page returns a page, also when it is asked for by a path that it had earlier.
func (s *Service) Page(ctx context.Context, p string) (*store.WikiPage, error) {
	if err := s.ready(ctx); err != nil {
		return nil, err
	}
	id, err := s.store.WikiPageID(ctx, s.store.DB(), p)
	if err != nil {
		return nil, err
	}
	return s.store.WikiPageByID(ctx, s.store.DB(), id)
}

// Export returns a page, or with below the page and all pages under it, in tree order.
func (s *Service) Export(ctx context.Context, p string, below bool) ([]store.WikiPage, error) {
	if err := s.ready(ctx); err != nil {
		return nil, err
	}
	if p != "" {
		id, err := s.store.WikiPageID(ctx, s.store.DB(), p)
		if err != nil {
			return nil, err
		}
		if p, err = s.store.WikiPagePath(ctx, s.store.DB(), id); err != nil {
			return nil, err
		}
	}
	return s.store.WikiSubtree(ctx, s.store.DB(), p, below)
}

// Search is the full text search.
func (s *Service) Search(ctx context.Context, query string, limit int) ([]store.WikiHit, error) {
	if err := s.ready(ctx); err != nil {
		return nil, err
	}
	return s.store.SearchWiki(ctx, s.store.DB(), query, limit)
}

// revision looks up a commit named in a request.
func (s *Service) revision(ctx context.Context, field, id string) (*store.WikiRevision, error) {
	r, err := s.store.WikiRevision(ctx, s.store.DB(), id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, &InputError{field, "is not a revision of the wiki"}
	}
	return r, err
}

func (s *Service) seqBefore(ctx context.Context, before string) (int64, error) {
	if before == "" {
		return 0, nil
	}
	r, err := s.revision(ctx, "before", before)
	if err != nil {
		return 0, err
	}
	return r.Seq, nil
}

// History returns the commits that changed a page, newest first, following it through renames.
func (s *Service) History(ctx context.Context, p, before string, limit int) ([]store.WikiPageRevision, error) {
	if err := s.ready(ctx); err != nil {
		return nil, err
	}
	seq, err := s.seqBefore(ctx, before)
	if err != nil {
		return nil, err
	}
	db := s.store.DB()
	id, err := s.store.WikiPageID(ctx, db, p)
	if errors.Is(err, store.ErrNotFound) { // perhaps a deleted one
		id, _, err = s.store.WikiPageIDAt(ctx, db, p, 1<<62)
	}
	if err != nil {
		return nil, err
	}
	return s.store.WikiPageHistory(ctx, db, id, seq, limit)
}

// RecentChanges returns the latest changes of the whole wiki.
func (s *Service) RecentChanges(ctx context.Context, before string, limit int) ([]store.WikiCommitChanges, error) {
	if err := s.ready(ctx); err != nil {
		return nil, err
	}
	seq, err := s.seqBefore(ctx, before)
	if err != nil {
		return nil, err
	}
	return s.store.WikiRecentChanges(ctx, s.store.DB(), seq, limit)
}

// pageState is a page as of a commit.
type pageState struct {
	id     int64
	seq    int64  // the commit the content is read from
	commit string // its id
	path   string // where the page was
	change *store.WikiChange
	gone   bool // it was deleted at the time; the content is the last one before
}

// stateAt finds the page that a request means by a path and a commit: the page that has the
// path today, as it was then, or else the page that had the path then.
func (s *Service) stateAt(ctx context.Context, p string, rev *store.WikiRevision) (*pageState, error) {
	db := s.store.DB()
	id, err := s.store.WikiPageID(ctx, db, p)
	var c *store.WikiChange
	if err == nil {
		c, err = s.store.WikiPageStateAt(ctx, db, id, rev.Seq)
	}
	if errors.Is(err, store.ErrNotFound) {
		if id, _, err = s.store.WikiPageIDAt(ctx, db, p, rev.Seq); err != nil {
			return nil, err
		}
		c, err = s.store.WikiPageStateAt(ctx, db, id, rev.Seq)
	}
	if err != nil {
		return nil, err
	}
	st := &pageState{id: id, seq: rev.Seq, commit: rev.Revision, change: c}
	if c.Change == store.WikiDeleted {
		st.gone = true
		st.seq = c.Seq - 1
		if c, err = s.store.WikiPageStateAt(ctx, db, id, st.seq); err != nil {
			return nil, err
		}
		r, err := s.store.WikiRevisionBySeq(ctx, db, st.seq)
		if err != nil {
			return nil, err
		}
		st.commit = r.Revision
	}
	st.path = c.Path
	return st, nil
}

// contentAt reads the page's title and text (in the API's form) from the state's commit.
func (s *Service) contentAt(st *pageState) (title, body string, err error) {
	f, ok, err := s.repo.fileAt(plumbing.NewHash(st.commit), st.path+".md")
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", fmt.Errorf("wiki: %s.md is missing in %s", st.path, st.commit)
	}
	return s.readPage(snapshot{st.path + ".md": f}, st.path)
}

// PageAt returns a page as of a commit.
func (s *Service) PageAt(ctx context.Context, p, revision string) (*store.WikiPage, error) {
	if err := s.ready(ctx); err != nil {
		return nil, err
	}
	rev, err := s.revision(ctx, "revision", revision)
	if err != nil {
		return nil, err
	}
	st, err := s.stateAt(ctx, p, rev)
	if err != nil {
		return nil, err
	}
	if st.gone {
		return nil, store.ErrNotFound
	}
	last, err := s.store.WikiRevisionBySeq(ctx, s.store.DB(), st.change.Seq)
	if err != nil {
		return nil, err
	}
	page := &store.WikiPage{ID: st.id, Revision: last.Revision, UpdatedAt: last.CreatedAt, UpdatedBy: last.Author,
		Breadcrumbs: []store.WikiRef{}, Backlinks: []store.WikiRef{}}
	page.Path = st.path
	if page.Title, page.Body, err = s.contentAt(st); err != nil {
		return nil, err
	}
	if now, err := s.store.WikiPageByID(ctx, s.store.DB(), st.id); err == nil {
		page.Breadcrumbs, page.Backlinks = now.Breadcrumbs, now.Backlinks
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return page, nil
}

// Diff is a page at two commits.
type Diff struct {
	From     *store.WikiRevision `json:"from"` // null: the page did not exist before To
	To       *store.WikiRevision `json:"to"`
	OldTitle string              `json:"old_title"`
	NewTitle string              `json:"new_title"`
	Old      string              `json:"old"`
	New      string              `json:"new"`
}

// Diff returns what a page was at two commits. Without to: the latest one; without from: the
// page's change before to, so that the difference is what to did.
func (s *Service) Diff(ctx context.Context, p, from, to string) (*Diff, error) {
	if err := s.ready(ctx); err != nil {
		return nil, err
	}
	db := s.store.DB()
	var d Diff
	var err error
	if to != "" {
		d.To, err = s.revision(ctx, "to", to)
	} else {
		var page *store.WikiPage
		if page, err = s.Page(ctx, p); err == nil {
			d.To, err = s.store.WikiRevision(ctx, db, page.Revision)
		}
	}
	if err != nil {
		return nil, err
	}
	st, err := s.stateAt(ctx, p, d.To)
	if err != nil {
		return nil, err
	}
	if !st.gone {
		if d.NewTitle, d.New, err = s.contentAt(st); err != nil {
			return nil, err
		}
	}
	if from != "" {
		if d.From, err = s.revision(ctx, "from", from); err != nil {
			return nil, err
		}
	} else {
		before, err := s.store.WikiPageStateAt(ctx, db, st.id, st.change.Seq-1)
		if errors.Is(err, store.ErrNotFound) {
			return &d, nil
		}
		if err != nil {
			return nil, err
		}
		if d.From, err = s.store.WikiRevisionBySeq(ctx, db, before.Seq); err != nil {
			return nil, err
		}
	}
	c, err := s.store.WikiPageStateAt(ctx, db, st.id, d.From.Seq)
	if errors.Is(err, store.ErrNotFound) || (err == nil && c.Change == store.WikiDeleted) {
		return &d, nil
	}
	if err != nil {
		return nil, err
	}
	d.OldTitle, d.Old, err = s.contentAt(&pageState{commit: d.From.Revision, path: c.Path})
	return &d, err
}

// ---- Media ----

// MediaURL is where the application serves an uploaded file.
func MediaURL(name string) string { return mediaURL + name }

// AddMedia commits an uploaded file and returns its name: made from the given one, so people
// recognize it in the repository, and from the content, so the same file is stored once. ext is
// the extension the file gets ("" for none).
func (s *Service) AddMedia(ctx context.Context, by *store.User, filename, ext string, content []byte) (string, error) {
	sum := sha256.Sum256(content)
	base := strings.TrimSuffix(filename, filepath.Ext(filename))
	name := Slugify(base) + "-" + hex.EncodeToString(sum[:6])
	if ext != "" {
		name += "." + ext
	}
	if !mediaNamePattern.MatchString(name) {
		return "", &InputError{"file", "has an unusable name"}
	}
	return name, s.change(ctx, by, func(e *edit) (message, error) {
		f, err := s.repo.addBlob(content)
		e.files[mediaDir+"/"+name] = f
		return newMessage("", "Upload "+NormalizeTitle(filename)), err
	})
}

// Media returns an uploaded file and an identifier of its content.
func (s *Service) Media(ctx context.Context, name string) (content []byte, id string, err error) {
	if err := s.ready(ctx); err != nil {
		return nil, "", err
	}
	if !mediaNamePattern.MatchString(name) {
		return nil, "", store.ErrNotFound
	}
	head, err := s.repo.head()
	if err != nil {
		return nil, "", err
	}
	f, ok, err := s.repo.fileAt(head, mediaDir+"/"+name)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", store.ErrNotFound
	}
	content, err = s.repo.blob(f.hash)
	return content, f.hash.String(), err
}

// ---- Changes ----

// edit is a change in the making.
type edit struct {
	s     *Service
	ctx   context.Context
	base  snapshot
	files snapshot
	tree  bool // titles, paths or order changed
}

// change runs fn on the current files and commits the result. If fn leaves everything as it
// was, there is no commit.
func (s *Service) change(ctx context.Context, by *store.User, fn func(e *edit) (message, error)) error {
	// Once begun, a change is finished even if the client is gone.
	ctx = context.WithoutCancel(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readyLocked(ctx); err != nil {
		return err
	}
	head, err := s.repo.head()
	if err != nil {
		return err
	}
	files, err := s.repo.snapshotAt(head)
	if err != nil {
		return err
	}
	e := &edit{s: s, ctx: ctx, base: files, files: files.clone()}
	msg, err := fn(e)
	if err != nil {
		return err
	}
	if e.files.equal(e.base) {
		return nil
	}
	var afterSeq int64
	if !head.IsZero() {
		r, err := s.store.WikiRevision(ctx, s.store.DB(), head.String())
		if err != nil {
			return err
		}
		afterSeq = r.Seq
	}
	s.current.Store(false) // whatever happens from here on, the next use checks the index
	if _, err := s.repo.commit(head, e.files, msg.String(), author(by)); err != nil {
		return err
	}
	s.mirror.changed()
	if err := s.readyLocked(ctx); err != nil {
		return err
	}
	if err := s.store.PublishWikiChanges(ctx, by.ID, afterSeq, e.tree); err != nil {
		s.log.Error("cannot publish the wiki's changes", "err", err)
	}
	return nil
}

func (e *edit) put(p, title, body string) error {
	f, err := e.s.repo.addBlob(renderFile(title, toFile(body, p)))
	if err != nil {
		return err
	}
	e.files[p+".md"] = f
	return nil
}

// siblings lists the pages directly below parent in their order.
func (e *edit) siblings(parent string) ([]string, error) {
	var slugs []string
	for _, p := range e.files.pages() {
		if dirOf(p) == parent {
			slugs = append(slugs, slugOf(p))
		}
	}
	order, err := e.s.orderOf(e.files, parent)
	return arrange(slugs, order), err
}

func (e *edit) setOrder(parent string, slugs []string) error {
	name := join(parent, orderFile)
	if len(slugs) == 0 {
		delete(e.files, name)
		return nil
	}
	f, err := e.s.repo.addBlob([]byte(strings.Join(slugs, "\n") + "\n"))
	e.files[name] = f
	return err
}

func without(list []string, s string) []string {
	var out []string
	for _, v := range list {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}

// place writes the order below parent with slug in front of before, or last.
func (e *edit) place(parent, slug, before string) error {
	list, err := e.siblings(parent)
	if err != nil {
		return err
	}
	var out []string
	for _, v := range without(list, slug) {
		if v == before {
			out = append(out, slug)
		}
		out = append(out, v)
	}
	if before == "" {
		out = append(out, slug)
	}
	return e.setOrder(parent, out)
}

// freeSlug derives a page's name from its title; self (a path or "") does not count as taken.
func (e *edit) freeSlug(parent, slug, self string) string {
	return uniqueSlug(slug, func(s string) bool {
		p := join(parent, s)
		if p == self {
			return false
		}
		if e.files.hasPage(p) {
			return true
		}
		for name := range e.files { // left-over files below it would become its children
			if strings.HasPrefix(name, p+"/") {
				return true
			}
		}
		return false
	})
}

// relocate moves a page with everything below it and corrects the links in all pages.
func (e *edit) relocate(from, to string) error {
	moved := func(p string) string {
		if inSubtree(p, from) {
			return to + p[len(from):]
		}
		return p
	}
	type page struct{ path, title, body string }
	var rewritten []page
	for _, p := range e.files.pages() {
		title, body, err := e.s.readPage(e.files, p)
		if err != nil {
			return err
		}
		np, nb := moved(p), mapPages(body, moved)
		if len(np) > maxPath {
			return &InputError{"parent_path", "would make the paths of the pages too long"}
		}
		if np != p || nb != body {
			rewritten = append(rewritten, page{np, title, nb})
		}
	}
	for name, f := range e.files.clone() {
		if name == from+".md" {
			delete(e.files, name)
		} else if strings.HasPrefix(name, from+"/") {
			delete(e.files, name)
			e.files[to+name[len(from):]] = f
		}
	}
	for _, p := range rewritten {
		if err := e.put(p.path, p.title, p.body); err != nil {
			return err
		}
	}
	return nil
}

// linker brings the links of a new text into their final form.
type linker struct {
	e *edit
	// seq is the commit the text was written against: a link means the page that was there then.
	seq int64
	// own translates links to pages that do not exist, for texts that come back together.
	own    func(p string) string
	titles map[string]string // lower case title → path
}

func (e *edit) linker(seq int64) (*linker, error) {
	refs, err := e.s.store.WikiTitles(e.ctx, e.s.store.DB())
	if err != nil {
		return nil, err
	}
	l := &linker{e: e, seq: seq, titles: map[string]string{}}
	for _, r := range refs {
		l.addTitle(r.Title, r.Path)
	}
	return l, nil
}

func (l *linker) addTitle(title, p string) {
	key := strings.ToLower(NormalizeTitle(title))
	if _, taken := l.titles[key]; !taken {
		l.titles[key] = p
	}
}

// pages follows links to where the pages are now.
func (l *linker) pages(text string) (string, error) {
	st, db := l.e.s.store, l.e.s.store.DB()
	var failed error
	text = rewriteLinks(text, func(dest string) string {
		if rest, ok := strings.CutPrefix(dest, l.e.s.baseURL); ok && l.e.s.baseURL != "" &&
			(strings.HasPrefix(rest, pageURL) || strings.HasPrefix(rest, mediaURL)) {
			dest = rest
		}
		p, suffix, ok := pageTarget(dest)
		if !ok {
			return dest
		}
		now, err := "", store.ErrNotFound
		if l.seq > 0 {
			var id int64
			if id, _, err = st.WikiPageIDAt(l.e.ctx, db, p, l.seq); err == nil {
				now, err = st.WikiPagePath(l.e.ctx, db, id)
			}
		}
		if errors.Is(err, store.ErrNotFound) {
			var id int64
			if id, err = st.WikiPageID(l.e.ctx, db, p); err == nil {
				now, err = st.WikiPagePath(l.e.ctx, db, id)
			}
		}
		switch {
		case err == nil:
			p = now
		case !errors.Is(err, store.ErrNotFound):
			failed = err
		case l.own != nil:
			p = l.own(p)
		}
		return pageURL + p + suffix
	}, nil)
	return text, failed
}

// shorthands turns [[Title]] into a link if there is such a page.
func (l *linker) shorthands(text string) string {
	if !strings.Contains(text, "[[") {
		return text
	}
	return rewriteLinks(text, func(d string) string { return d }, func(title, label string) (string, bool) {
		p, ok := l.titles[strings.ToLower(NormalizeTitle(title))]
		if !ok {
			return "", false
		}
		if label == "" {
			label = title
		}
		return "[" + label + "](" + pageURL + p + ")", true
	})
}

// allShorthands does the same in all pages, for when a title has appeared.
func (l *linker) allShorthands() error {
	for _, p := range l.e.files.pages() {
		title, body, err := l.e.s.readPage(l.e.files, p)
		if err != nil {
			return err
		}
		if nb := l.shorthands(body); nb != body {
			if err := l.e.put(p, title, nb); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkTitle(title string) (string, error) {
	title = NormalizeTitle(title)
	switch {
	case title == "":
		return "", &InputError{"title", "is required"}
	case utf8.RuneCountInString(title) > maxTitle:
		return "", &InputError{"title", fmt.Sprintf("must not be longer than %d characters", maxTitle)}
	}
	return title, nil
}

func cleanBody(body string) string { return normalizeText(strings.ReplaceAll(body, "\x00", "")) }

// existing resolves the path of a page that a request refers to in a field; "" stays "".
func (e *edit) existing(field, p string) (string, error) {
	if p == "" {
		return "", nil
	}
	id, err := e.s.store.WikiPageID(e.ctx, e.s.store.DB(), p)
	if err == nil {
		p, err = e.s.store.WikiPagePath(e.ctx, e.s.store.DB(), id)
	}
	if errors.Is(err, store.ErrNotFound) {
		return "", &InputError{field, "is not a page"}
	}
	return p, err
}

// Create adds a page as the last one below parent ("" for the top level).
func (s *Service) Create(ctx context.Context, by *store.User, parent, title, body string) (*store.WikiPage, error) {
	title, err := checkTitle(title)
	if err != nil {
		return nil, err
	}
	var p string
	err = s.change(ctx, by, func(e *edit) (message, error) {
		msg := newMessage("", fmt.Sprintf("Create %q", quoted(title)))
		parent, err := e.existing("parent_path", parent)
		if err != nil {
			return msg, err
		}
		slug := e.freeSlug(parent, Slugify(title), "")
		if p = join(parent, slug); len(p) > maxPath {
			return msg, &InputError{"parent_path", "is nested too deeply"}
		}
		l, err := e.linker(0)
		if err != nil {
			return msg, err
		}
		l.addTitle(title, p)
		text, err := l.pages(cleanBody(body))
		if err != nil {
			return msg, err
		}
		if err := e.put(p, title, text); err != nil {
			return msg, err
		}
		if err := l.allShorthands(); err != nil {
			return msg, err
		}
		e.tree = true
		return msg, e.place(parent, slug, "")
	})
	if err != nil {
		return nil, err
	}
	return s.Page(ctx, p)
}

// quoted is a string that %q prints as "text", without escaping anything.
type quoted string

// Format implements fmt.Formatter.
func (q quoted) Format(f fmt.State, _ rune) { fmt.Fprint(f, `"`+string(q)+`"`) }

// Update is a new version of a page. A nil Title or Body stays as it is.
type Update struct {
	Title        *string
	Body         *string
	BaseRevision string
	Message      string
}

// Save writes a new version of a page. If the page has changed since the version the user
// started from, both changes are combined; merged tells so. If that is impossible, the
// error is a *ConflictError and nothing is written.
func (s *Service) Save(ctx context.Context, by *store.User, p string, up Update) (page *store.WikiPage, merged bool, err error) {
	if up.Title != nil {
		title, err := checkTitle(*up.Title)
		if err != nil {
			return nil, false, err
		}
		up.Title = &title
	}
	var id int64
	err = s.change(ctx, by, func(e *edit) (message, error) {
		var none message
		db := s.store.DB()
		base, err := s.store.WikiRevision(ctx, db, up.BaseRevision)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return none, err
		}
		// The path is the one the user sees: that of the version they started from, or of today.
		err = store.ErrNotFound
		var gone int64
		if base != nil {
			id, gone, err = s.store.WikiPageIDAt(ctx, db, p, base.Seq)
		}
		if errors.Is(err, store.ErrNotFound) || gone > 0 {
			id, err = s.store.WikiPageID(ctx, db, p)
		}
		if errors.Is(err, store.ErrNotFound) {
			// Not there. If it ever was, it has been deleted while the user was writing.
			if _, _, was := s.store.WikiPageIDAt(ctx, db, p, 1<<62); was == nil {
				err = &ConflictError{}
			}
		}
		if err != nil {
			return none, err
		}
		now, err := s.store.WikiPageByID(ctx, db, id)
		if errors.Is(err, store.ErrNotFound) {
			return none, &ConflictError{}
		}
		if err != nil {
			return none, err
		}
		if base == nil {
			return none, &ConflictError{now} // nothing to compare with
		}
		was, err := s.store.WikiPageStateAt(ctx, db, id, base.Seq)
		if errors.Is(err, store.ErrNotFound) || (err == nil && was.Change == store.WikiDeleted) {
			return none, &ConflictError{now}
		}
		if err != nil {
			return none, err
		}
		oldTitle, oldBody, err := s.contentAt(&pageState{commit: base.Revision, path: was.Path})
		if err != nil {
			return none, err
		}
		l, err := e.linker(base.Seq)
		if err != nil {
			return none, err
		}
		// Links that were corrected since must not look like changes.
		if oldBody, err = l.pages(oldBody); err != nil {
			return none, err
		}

		title, body := now.Title, now.Body
		if up.Title != nil && *up.Title != oldTitle {
			if now.Title != oldTitle && now.Title != *up.Title {
				return none, &ConflictError{now}
			}
			title = *up.Title
		}
		if up.Body != nil {
			mine, err := l.pages(cleanBody(*up.Body))
			if err != nil {
				return none, err
			}
			mine = l.shorthands(mine)
			var ok bool
			if body, ok = merge3(oldBody, now.Body, mine); !ok {
				return none, &ConflictError{now}
			}
			merged = body != mine
		}
		merged = merged || (up.Title != nil && title != *up.Title)
		return e.rewrite(l, now, title, body, up.Message, fmt.Sprintf("Edit %q", quoted(title)))
	})
	if err != nil {
		return nil, false, err
	}
	page, err = s.store.WikiPageByID(ctx, s.store.DB(), id)
	return page, merged, err
}

// rewrite gives an existing page a new title and text. A new title can mean a new path.
func (e *edit) rewrite(l *linker, now *store.WikiPage, title, body, users, description string) (message, error) {
	if title == now.Title {
		if body == now.Body {
			return message{}, nil
		}
		return newMessage(users, description), e.put(now.Path, title, body)
	}
	if strings.HasPrefix(description, "Edit ") {
		description = fmt.Sprintf("Rename %q to %q", quoted(now.Title), quoted(title))
	}
	msg := newMessage(users, description)
	e.tree = true
	parent, slug := dirOf(now.Path), slugOf(now.Path)
	if want := Slugify(title); want != Slugify(now.Title) {
		slug = e.freeSlug(parent, want, now.Path)
	}
	p := join(parent, slug)
	if err := e.put(now.Path, title, body); err != nil {
		return msg, err
	}
	if p != now.Path {
		order, err := e.siblings(parent)
		if err != nil {
			return msg, err
		}
		if err := e.relocate(now.Path, p); err != nil {
			return msg, err
		}
		for i := range order {
			if order[i] == slugOf(now.Path) {
				order[i] = slug
			}
		}
		if err := e.setOrder(parent, order); err != nil {
			return msg, err
		}
		msg.moved = []pathMove{{from: now.Path, to: p}}
		for t, at := range l.titles {
			if inSubtree(at, now.Path) {
				l.titles[t] = p + at[len(now.Path):]
			}
		}
	}
	l.addTitle(title, p)
	return msg, l.allShorthands()
}

// Move puts a page with everything below it under parent ("" for the top level), in front of
// the page before, or last if before is "".
func (s *Service) Move(ctx context.Context, by *store.User, p, parent, before string) (*store.WikiPage, error) {
	var id int64
	err := s.change(ctx, by, func(e *edit) (message, error) {
		var none message
		var err error
		if id, err = s.store.WikiPageID(ctx, s.store.DB(), p); err != nil {
			return none, err
		}
		now, err := s.store.WikiPageByID(ctx, s.store.DB(), id)
		if err != nil {
			return none, err
		}
		if parent, err = e.existing("parent_path", parent); err != nil {
			return none, err
		}
		if before, err = e.existing("before_path", before); err != nil {
			return none, err
		}
		if inSubtree(parent, now.Path) {
			return none, &InputError{"parent_path", "must not be the page itself or a page below it"}
		}
		if before == now.Path {
			return none, nil // it is where it is
		}
		if before != "" && dirOf(before) != parent {
			return none, &InputError{"before_path", "is not a page directly below the new parent"}
		}
		from := dirOf(now.Path)
		msg := newMessage("", fmt.Sprintf("Reorder %q", quoted(now.Title)))
		slug := slugOf(now.Path)
		e.tree = true
		if parent != from {
			where := "to the top level"
			if parent != "" {
				title, _, err := s.readPage(e.files, parent)
				if err != nil {
					return none, err
				}
				where = fmt.Sprintf("below %q", quoted(title))
			}
			msg = newMessage("", fmt.Sprintf("Move %q %s", quoted(now.Title), where))
			slug = e.freeSlug(parent, slug, "")
			to := join(parent, slug)
			if err := e.relocate(now.Path, to); err != nil {
				return none, err
			}
			rest, err := e.siblings(from)
			if err != nil {
				return none, err
			}
			if err := e.setOrder(from, rest); err != nil {
				return none, err
			}
			msg.moved = []pathMove{{from: now.Path, to: to}}
		}
		if before != "" {
			before = slugOf(before)
		}
		return msg, e.place(parent, slug, before)
	})
	if err != nil {
		return nil, err
	}
	return s.store.WikiPageByID(ctx, s.store.DB(), id)
}

// Delete removes a page and everything below it. The history keeps them.
func (s *Service) Delete(ctx context.Context, by *store.User, p string) error {
	return s.change(ctx, by, func(e *edit) (message, error) {
		var none message
		id, err := s.store.WikiPageID(ctx, s.store.DB(), p)
		if err != nil {
			return none, err
		}
		now, err := s.store.WikiPageByID(ctx, s.store.DB(), id)
		if err != nil {
			return none, err
		}
		below := -1 // not counting the page itself
		for _, q := range e.files.pages() {
			if inSubtree(q, now.Path) {
				delete(e.files, q+".md")
				delete(e.files, q+"/"+orderFile)
				below++
			}
		}
		description := fmt.Sprintf("Delete %q", quoted(now.Title))
		switch below {
		case 0:
		case 1:
			description += " and the page below it"
		default:
			description += fmt.Sprintf(" and the %d pages below it", below)
		}
		rest, err := e.siblings(dirOf(now.Path))
		if err != nil {
			return none, err
		}
		e.tree = true
		return newMessage("", description), e.setOrder(dirOf(now.Path), rest)
	})
}

// Restore gives a page the title and text it had at a commit. A deleted page comes back, along
// with the pages below it that were deleted, too; for such a page the commit may also be the
// one that deleted it.
func (s *Service) Restore(ctx context.Context, by *store.User, p, revision string) (*store.WikiPage, error) {
	var id int64
	err := s.change(ctx, by, func(e *edit) (message, error) {
		var none message
		db := s.store.DB()
		rev, err := s.revision(ctx, "revision", revision)
		if err != nil {
			return none, err
		}
		st, err := s.stateAt(ctx, p, rev)
		if err != nil {
			return none, err
		}
		id = st.id
		l, err := e.linker(st.seq)
		if err != nil {
			return none, err
		}
		title, body, err := s.contentAt(st)
		if err != nil {
			return none, err
		}
		now, err := s.store.WikiPageByID(ctx, db, id)
		if err == nil {
			if body, err = l.pages(body); err != nil {
				return none, err
			}
			from, err := s.store.WikiRevisionBySeq(ctx, db, st.seq)
			if err != nil {
				return none, err
			}
			return e.rewrite(l, now, title, body, "", fmt.Sprintf("Restore %q as of %s", quoted(title),
				from.CreatedAt.Local().Format("2006-01-02 15:04")))
		}
		if !errors.Is(err, store.ErrNotFound) {
			return none, err
		}
		return e.undelete(l, st, title)
	})
	if err != nil {
		return nil, err
	}
	return s.store.WikiPageByID(ctx, s.store.DB(), id)
}

func (e *edit) undelete(l *linker, st *pageState, title string) (message, error) {
	msg := newMessage("", fmt.Sprintf("Restore the deleted page %q", quoted(title)))
	s, db := e.s, e.s.store.DB()
	old, err := s.repo.snapshotAt(plumbing.NewHash(st.commit))
	if err != nil {
		return msg, err
	}
	parent := parentPage(st.path, e.files.hasPage)
	slug := e.freeSlug(parent, slugOf(st.path), "")
	root := join(parent, slug)
	l.own = func(p string) string {
		if inSubtree(p, st.path) {
			return root + p[len(st.path):]
		}
		return p
	}
	for _, p := range old.pages() {
		if !inSubtree(p, st.path) {
			continue
		}
		id, _, err := s.store.WikiPageIDAt(e.ctx, db, p, st.seq)
		if err != nil {
			return msg, err
		}
		if _, err := s.store.WikiPagePath(e.ctx, db, id); err == nil {
			continue // it lives on elsewhere
		} else if !errors.Is(err, store.ErrNotFound) {
			return msg, err
		}
		t, body, err := s.readPage(old, p)
		if err != nil {
			return msg, err
		}
		if body, err = l.pages(body); err != nil {
			return msg, err
		}
		np := l.own(p)
		if err := e.put(np, t, body); err != nil {
			return msg, err
		}
		if order, ok := old[p+"/"+orderFile]; ok {
			e.files[np+"/"+orderFile] = order
		}
	}
	e.tree = true
	msg.restored = []pathMove{{from: st.path, to: root, revision: st.commit}}
	return msg, e.place(parent, slug, "")
}

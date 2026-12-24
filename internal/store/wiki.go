package store

import (
	"context"
	"database/sql"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/events"
)

// The index of the wiki (docs/api.md, Wiki). The wiki itself is a git repository; internal/wiki
// writes it, and is the only caller of the writing half of this file.

// The kinds of change to a wiki page.
const (
	WikiAdded   = "added"
	WikiChanged = "changed"
	WikiMoved   = "moved"
	WikiDeleted = "deleted"
)

// WikiSystemEmailDomain is the domain of the commit address of users who have none:
// user-<id>@ this. It leads back from a commit to the user.
const WikiSystemEmailDomain = "beeproject.invalid"

// WikiRef names a page.
type WikiRef struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

// WikiNode is an entry of the page tree.
type WikiNode struct {
	WikiRef
	Children  []*WikiNode `json:"children"`
	UpdatedAt Time        `json:"updated_at"`
}

// WikiPage is a page with its text.
type WikiPage struct {
	WikiRef
	Body        string    `json:"body"`
	Revision    string    `json:"revision"`
	UpdatedAt   Time      `json:"updated_at"`
	UpdatedBy   *User     `json:"updated_by"`
	Breadcrumbs []WikiRef `json:"breadcrumbs"`
	Backlinks   []WikiRef `json:"backlinks"`

	ID int64 `json:"-"`
}

// WikiRevision is a commit.
type WikiRevision struct {
	Revision   string `json:"revision"`
	Message    string `json:"message"`
	Automatic  bool   `json:"automatic"`
	Author     *User  `json:"author"`
	AuthorName string `json:"author_name"`
	CreatedAt  Time   `json:"created_at"`

	Seq int64 `json:"-"`
}

// WikiPageRevision is a commit as seen from one page: where the page was and what happened.
type WikiPageRevision struct {
	WikiRevision
	Path   string `json:"path"`
	Title  string `json:"title"`
	Change string `json:"change"`
}

// WikiPageChange is a page in the list of recent changes.
type WikiPageChange struct {
	WikiRef
	OldPath *string `json:"old_path"`
	Change  string  `json:"change"`
}

// WikiCommitChanges is an entry of the recent changes.
type WikiCommitChanges struct {
	Revision WikiRevision     `json:"revision"`
	Pages    []WikiPageChange `json:"pages"`
}

// WikiHit is a search result. In Snippet, matches are between U+0002 and U+0003.
type WikiHit struct {
	WikiRef
	Snippet string `json:"snippet"`
}

// ---- Writing the index ----

// WikiHead returns the commit the index describes, "" if it is empty.
func (s *Store) WikiHead(ctx context.Context, q Queryer) (string, error) {
	var head string
	err := q.QueryRowContext(ctx, `SELECT head FROM wiki_index WHERE id = 1`).Scan(&head)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return head, err
}

// SetWikiHead records the commit the index describes.
func (s *Store) SetWikiHead(ctx context.Context, q Queryer, head string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO wiki_index (id, head) VALUES (1, ?)
		ON CONFLICT (id) DO UPDATE SET head = excluded.head`, head)
	return err
}

// ClearWikiIndex empties the index.
func (s *Store) ClearWikiIndex(ctx context.Context, q Queryer) error {
	for _, table := range []string{"wiki_index", "wiki_links", "wiki_changes", "wiki_revisions", "wiki_pages", "wiki_fts", "wiki_fts_parts"} {
		if _, err := q.ExecContext(ctx, `DELETE FROM `+table); err != nil {
			return err
		}
	}
	return nil
}

// AddWikiRevision appends a commit and returns its number.
func (s *Store) AddWikiRevision(ctx context.Context, q Queryer, r WikiRevision, authorEmail string) (int64, error) {
	var seq int64
	err := q.QueryRowContext(ctx, `
		INSERT INTO wiki_revisions (seq, revision, message, automatic, author_name, author_email, created_at)
		VALUES ((SELECT coalesce(max(seq), 0) + 1 FROM wiki_revisions), ?, ?, ?, ?, ?, ?) RETURNING seq`,
		r.Revision, r.Message, r.Automatic, r.AuthorName, authorEmail, r.CreatedAt).Scan(&seq)
	return seq, err
}

// WikiChange is a row of the page history.
type WikiChange struct {
	Seq     int64
	PageID  int64
	Path    string
	OldPath *string
	Title   string
	Change  string
	Implied bool
}

// AddWikiChange appends to a page's history. A PageID of 0 creates the page; the id is
// returned. Path and content of the page are set by SetWikiPaths and SetWikiContent.
func (s *Store) AddWikiChange(ctx context.Context, q Queryer, c WikiChange) (int64, error) {
	if c.PageID == 0 {
		// Rows are never deleted, so the ids come out the same whenever the index is rebuilt.
		if err := q.QueryRowContext(ctx, `INSERT INTO wiki_pages (id, title)
			VALUES ((SELECT coalesce(max(id), 0) + 1 FROM wiki_pages), ?) RETURNING id`, c.Title).Scan(&c.PageID); err != nil {
			return 0, err
		}
	}
	_, err := q.ExecContext(ctx, `
		INSERT INTO wiki_changes (seq, page_id, path, old_path, title, change, implied) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.Seq, c.PageID, c.Path, c.OldPath, c.Title, c.Change, c.Implied)
	if err != nil {
		return 0, err
	}
	_, err = q.ExecContext(ctx, `UPDATE wiki_pages SET title = ? WHERE id = ?`, c.Title, c.PageID)
	return c.PageID, err
}

// WikiPagePaths returns path → id of the existing pages.
func (s *Store) WikiPagePaths(ctx context.Context, q Queryer) (map[string]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT path, id FROM wiki_pages WHERE path IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var p string
		var id int64
		if err := rows.Scan(&p, &id); err != nil {
			return nil, err
		}
		out[p] = id
	}
	return out, rows.Err()
}

// WikiPageBlobs returns id → git id of the content that is indexed, for the existing pages.
func (s *Store) WikiPageBlobs(ctx context.Context, q Queryer) (map[int64]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, blob FROM wiki_pages WHERE path IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var blob string
		if err := rows.Scan(&id, &blob); err != nil {
			return nil, err
		}
		out[id] = blob
	}
	return out, rows.Err()
}

// SetWikiPaths sets the paths of all existing pages in tree order; pages that are not in the
// list are deleted ones.
func (s *Store) SetWikiPaths(ctx context.Context, q Queryer, order []string, ids map[string]int64) error {
	// In two steps, so that pages can swap paths without violating uniqueness.
	if _, err := q.ExecContext(ctx, `UPDATE wiki_pages SET path = NULL`); err != nil {
		return err
	}
	for i, p := range order {
		if _, err := q.ExecContext(ctx, `UPDATE wiki_pages SET path = ?, position = ? WHERE id = ?`, p, i+1, ids[p]); err != nil {
			return err
		}
	}
	for _, sql := range []string{
		`UPDATE wiki_pages SET body = '', blob = '', position = 0 WHERE path IS NULL`,
		`DELETE FROM wiki_links WHERE page_id IN (SELECT id FROM wiki_pages WHERE path IS NULL)`,
		`DELETE FROM wiki_fts WHERE rowid IN (SELECT id FROM wiki_pages WHERE path IS NULL)`,
		`DELETE FROM wiki_fts_parts WHERE rowid IN (SELECT id FROM wiki_pages WHERE path IS NULL)`,
	} {
		if _, err := q.ExecContext(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}

// WikiContent is what the index holds of a page's text.
type WikiContent struct {
	Title string
	Body  string   // as the API delivers it
	Plain string   // for the full text search
	Blob  string   // git id
	Links []string // paths of the pages it links to
}

// SetWikiContent replaces the indexed content of a page.
func (s *Store) SetWikiContent(ctx context.Context, q Queryer, id int64, c WikiContent) error {
	if _, err := q.ExecContext(ctx, `UPDATE wiki_pages SET title = ?, body = ?, blob = ? WHERE id = ?`,
		c.Title, c.Body, c.Blob, id); err != nil {
		return err
	}
	for _, table := range []string{"wiki_fts", "wiki_fts_parts"} {
		if _, err := q.ExecContext(ctx, `DELETE FROM `+table+` WHERE rowid = ?`, id); err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO `+table+` (rowid, title, body) VALUES (?, ?, ?)`, id, c.Title, c.Plain); err != nil {
			return err
		}
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM wiki_links WHERE page_id = ?`, id); err != nil {
		return err
	}
	for _, target := range c.Links {
		if _, err := q.ExecContext(ctx, `INSERT INTO wiki_links (page_id, target) VALUES (?, ?)`, id, target); err != nil {
			return err
		}
	}
	return nil
}

// ---- Finding pages ----

// WikiPageID returns the page at a path. A path that a page has left leads to that page, unless
// another one has taken it.
func (s *Store) WikiPageID(ctx context.Context, q Queryer, path string) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM wiki_pages WHERE path = ?`, path).Scan(&id)
	if err == sql.ErrNoRows {
		err = q.QueryRowContext(ctx, `
			SELECT c.page_id FROM wiki_changes c JOIN wiki_pages p ON p.id = c.page_id
			WHERE c.old_path = ? AND p.path IS NOT NULL ORDER BY c.seq DESC LIMIT 1`, path).Scan(&id)
	}
	return id, notFound(err)
}

// WikiPagePath returns the current path of a page, or ErrNotFound if it is deleted.
func (s *Store) WikiPagePath(ctx context.Context, q Queryer, id int64) (string, error) {
	var p string
	return p, notFound(q.QueryRowContext(ctx, `SELECT path FROM wiki_pages WHERE id = ? AND path IS NOT NULL`, id).Scan(&p))
}

// WikiPageIDAt returns the page that was at a path after the commit seq. If that commit deleted
// it, or an earlier one did, deleted is the number of that commit, else 0.
func (s *Store) WikiPageIDAt(ctx context.Context, q Queryer, path string, seq int64) (id, deleted int64, err error) {
	// The last page to arrive at the path (or change there) …
	var at int64
	var change string
	err = q.QueryRowContext(ctx, `SELECT page_id, seq, change FROM wiki_changes WHERE path = ? AND seq <= ?
		ORDER BY seq DESC, change = 'deleted' LIMIT 1`, path, seq).Scan(&id, &at, &change)
	if err != nil {
		return 0, 0, notFound(err)
	}
	if change == WikiDeleted {
		return id, at, nil
	}
	// … unless it moved away since.
	var left bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM wiki_changes WHERE page_id = ? AND seq > ? AND seq <= ?)`,
		id, at, seq).Scan(&left); err != nil {
		return 0, 0, err
	}
	if left {
		return 0, 0, ErrNotFound
	}
	return id, 0, nil
}

// WikiPageStateAt returns the last change of a page up to the commit seq; ErrNotFound if the
// page did not exist yet.
func (s *Store) WikiPageStateAt(ctx context.Context, q Queryer, id, seq int64) (*WikiChange, error) {
	c := WikiChange{PageID: id}
	err := q.QueryRowContext(ctx, `SELECT seq, path, old_path, title, change, implied FROM wiki_changes
		WHERE page_id = ? AND seq <= ? ORDER BY seq DESC LIMIT 1`, id, seq).
		Scan(&c.Seq, &c.Path, &c.OldPath, &c.Title, &c.Change, &c.Implied)
	if err != nil {
		return nil, notFound(err)
	}
	return &c, nil
}

// WikiTitles returns all pages in tree order.
func (s *Store) WikiTitles(ctx context.Context, q Queryer) ([]WikiRef, error) {
	return queryWikiRefs(ctx, q, `SELECT path, title FROM wiki_pages WHERE path IS NOT NULL ORDER BY position`)
}

func queryWikiRefs(ctx context.Context, q Queryer, query string, args ...any) ([]WikiRef, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []WikiRef{}
	for rows.Next() {
		var r WikiRef
		if err := rows.Scan(&r.Path, &r.Title); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// ---- Reading ----

// wikiEdited joins the last change to a page (e) that somebody made to the page itself.
const wikiEdited = ` JOIN wiki_revisions e ON e.seq = (SELECT max(seq) FROM wiki_changes WHERE page_id = p.id AND implied = 0)`

// wikiAuthor joins the user a commit (alias given) belongs to, as u.
func wikiAuthor(alias string) string {
	return ` LEFT JOIN users u ON u.id = coalesce(
		(SELECT id FROM users WHERE email <> '' AND email = ` + alias + `.author_email COLLATE NOCASE ORDER BY last_login_at DESC, id LIMIT 1),
		(SELECT id FROM users WHERE 'user-' || id || '@` + WikiSystemEmailDomain + `' = ` + alias + `.author_email))`
}

// WikiTree returns the page tree.
func (s *Store) WikiTree(ctx context.Context, q Queryer) ([]*WikiNode, error) {
	rows, err := q.QueryContext(ctx, `SELECT p.path, p.title, e.created_at FROM wiki_pages p`+wikiEdited+`
		WHERE p.path IS NOT NULL ORDER BY p.position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roots := []*WikiNode{}
	nodes := map[string]*WikiNode{}
	for rows.Next() {
		n := &WikiNode{Children: []*WikiNode{}}
		if err := rows.Scan(&n.Path, &n.Title, &n.UpdatedAt); err != nil {
			return nil, err
		}
		nodes[n.Path] = n
		// Depth first, so every ancestor is there already.
		siblings := &roots
		for p := parentPath(n.Path); p != ""; p = parentPath(p) {
			if up := nodes[p]; up != nil {
				siblings = &up.Children
				break
			}
		}
		*siblings = append(*siblings, n)
	}
	return roots, rows.Err()
}

func parentPath(p string) string { return p[:max(strings.LastIndexByte(p, '/'), 0)] }

func (s *Store) wikiPages(ctx context.Context, q Queryer, tail string, args ...any) ([]WikiPage, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT p.id, p.path, p.title, p.body, r.revision, e.created_at, u.id, u.name, u.email, u.avatar_url
		FROM wiki_pages p
		JOIN wiki_revisions r ON r.seq = (SELECT max(seq) FROM wiki_changes WHERE page_id = p.id)`+
		wikiEdited+wikiAuthor("e")+` WHERE p.path IS NOT NULL `+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []WikiPage{}
	for rows.Next() {
		var p WikiPage
		var u nullableUser
		if err := rows.Scan(append([]any{&p.ID, &p.Path, &p.Title, &p.Body, &p.Revision, &p.UpdatedAt}, u.dest()...)...); err != nil {
			return nil, err
		}
		p.UpdatedBy = u.user()
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range list {
		if err := s.fillWikiPage(ctx, q, &list[i]); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (s *Store) fillWikiPage(ctx context.Context, q Queryer, p *WikiPage) (err error) {
	p.Breadcrumbs = []WikiRef{}
	for up := parentPath(p.Path); up != ""; up = parentPath(up) {
		found, err := queryWikiRefs(ctx, q, `SELECT path, title FROM wiki_pages WHERE path = ?`, up)
		if err != nil {
			return err
		}
		p.Breadcrumbs = append(found, p.Breadcrumbs...)
	}
	p.Backlinks, err = queryWikiRefs(ctx, q, `SELECT p.path, p.title FROM wiki_links l JOIN wiki_pages p ON p.id = l.page_id
		WHERE l.target = ? AND p.id <> ? AND p.path IS NOT NULL ORDER BY p.position`, p.Path, p.ID)
	return err
}

// WikiPageByID returns a page, or ErrNotFound if it is deleted.
func (s *Store) WikiPageByID(ctx context.Context, q Queryer, id int64) (*WikiPage, error) {
	list, err := s.wikiPages(ctx, q, `AND p.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// WikiSubtree returns a page and, if below is set, everything under it, in tree order. The
// path "" stands for the whole wiki.
func (s *Store) WikiSubtree(ctx context.Context, q Queryer, path string, below bool) ([]WikiPage, error) {
	if path == "" {
		return s.wikiPages(ctx, q, `ORDER BY p.position`)
	}
	// '0' is the character after '/': the range holds exactly the paths that begin with path/.
	return s.wikiPages(ctx, q, `AND (p.path = ? OR (? AND p.path > ? AND p.path < ?)) ORDER BY p.position`,
		path, below, path+"/", path+"0")
}

const wikiRevisionColumns = `r.seq, r.revision, r.message, r.automatic, r.author_name, r.created_at, u.id, u.name, u.email, u.avatar_url`

func (r *WikiRevision) dest(u *nullableUser) []any {
	return append([]any{&r.Seq, &r.Revision, &r.Message, &r.Automatic, &r.AuthorName, &r.CreatedAt}, u.dest()...)
}

// WikiRevision returns a commit by its id.
func (s *Store) WikiRevision(ctx context.Context, q Queryer, revision string) (*WikiRevision, error) {
	var r WikiRevision
	var u nullableUser
	err := q.QueryRowContext(ctx, `SELECT `+wikiRevisionColumns+` FROM wiki_revisions r`+wikiAuthor("r")+` WHERE r.revision = ?`, revision).
		Scan(r.dest(&u)...)
	if err != nil {
		return nil, notFound(err)
	}
	r.Author = u.user()
	return &r, nil
}

// WikiRevisionBySeq returns a commit by its number.
func (s *Store) WikiRevisionBySeq(ctx context.Context, q Queryer, seq int64) (*WikiRevision, error) {
	var revision string
	if err := q.QueryRowContext(ctx, `SELECT revision FROM wiki_revisions WHERE seq = ?`, seq).Scan(&revision); err != nil {
		return nil, notFound(err)
	}
	return s.WikiRevision(ctx, q, revision)
}

// WikiPageHistory returns the commits that changed a page, newest first; before > 0 limits
// them to those before that commit.
func (s *Store) WikiPageHistory(ctx context.Context, q Queryer, id, before int64, limit int) ([]WikiPageRevision, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+wikiRevisionColumns+`, c.path, c.title, c.change
		FROM wiki_changes c JOIN wiki_revisions r ON r.seq = c.seq`+wikiAuthor("r")+`
		WHERE c.page_id = ? AND (? = 0 OR c.seq < ?) ORDER BY c.seq DESC LIMIT ?`, id, before, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []WikiPageRevision{}
	for rows.Next() {
		var r WikiPageRevision
		var u nullableUser
		if err := rows.Scan(append(r.dest(&u), &r.Path, &r.Title, &r.Change)...); err != nil {
			return nil, err
		}
		r.Author = u.user()
		list = append(list, r)
	}
	return list, rows.Err()
}

// WikiRecentChanges returns the commits that changed pages, newest first, with the pages that
// were changed on purpose (not those that only came along).
func (s *Store) WikiRecentChanges(ctx context.Context, q Queryer, before int64, limit int) ([]WikiCommitChanges, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+wikiRevisionColumns+` FROM wiki_revisions r`+wikiAuthor("r")+`
		WHERE (? = 0 OR r.seq < ?) AND EXISTS (SELECT 1 FROM wiki_changes WHERE seq = r.seq AND implied = 0)
		ORDER BY r.seq DESC LIMIT ?`, before, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []WikiCommitChanges{}
	bySeq := map[int64]int{}
	var seqs []int64
	for rows.Next() {
		var c WikiCommitChanges
		var u nullableUser
		if err := rows.Scan(c.Revision.dest(&u)...); err != nil {
			return nil, err
		}
		c.Revision.Author = u.user()
		bySeq[c.Revision.Seq] = len(list)
		seqs = append(seqs, c.Revision.Seq)
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	ph, args := In(seqs)
	pages, err := q.QueryContext(ctx, `SELECT seq, path, title, old_path, change FROM wiki_changes
		WHERE implied = 0 AND seq IN (`+ph+`) ORDER BY seq, path`, args...)
	if err != nil {
		return nil, err
	}
	defer pages.Close()
	for pages.Next() {
		var seq int64
		var p WikiPageChange
		if err := pages.Scan(&seq, &p.Path, &p.Title, &p.OldPath, &p.Change); err != nil {
			return nil, err
		}
		c := &list[bySeq[seq]]
		c.Pages = append(c.Pages, p)
	}
	return list, pages.Err()
}

// SearchWiki finds the pages that contain all words of the query. Words match by their
// beginning; if that yields too little, also inside of longer words.
func (s *Store) SearchWiki(ctx context.Context, q Queryer, query string, limit int) ([]WikiHit, error) {
	hits := []WikiHit{}
	seen := map[string]bool{}
	run := func(table, match string, words int) error {
		if match == "" || len(hits) >= limit {
			return nil
		}
		rows, err := q.QueryContext(ctx, `
			SELECT p.path, p.title, snippet(`+table+`, 1, char(2), char(3), '…', ?)
			FROM `+table+` JOIN wiki_pages p ON p.id = `+table+`.rowid
			WHERE `+table+` MATCH ? ORDER BY bm25(`+table+`, 10.0, 1.0), p.position LIMIT ?`, words, match, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h WikiHit
			if err := rows.Scan(&h.Path, &h.Title, &h.Snippet); err != nil {
				return err
			}
			if !seen[h.Path] && len(hits) < limit {
				seen[h.Path] = true
				hits = append(hits, h)
			}
		}
		return rows.Err()
	}
	if err := run("wiki_fts", wikiMatch(query, "*", 1), 24); err != nil {
		return nil, err
	}
	// Trigrams need at least three characters; their snippets count characters, not words.
	if err := run("wiki_fts_parts", wikiMatch(query, "", 3), 64); err != nil {
		return nil, err
	}
	return hits, nil
}

// wikiMatch turns what a user types into an FTS5 expression: every word must occur, in one of
// its spellings. It returns "" if there is nothing to search for, or a word is too short.
func wikiMatch(query, suffix string, minLength int) string {
	words := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r)
	})
	if len(words) > 16 {
		words = words[:16]
	}
	var all []string
	for _, w := range words {
		var any []string
		for _, v := range wikiSpellings(w) {
			if utf8.RuneCountInString(v) >= minLength {
				any = append(any, `"`+v+`"`+suffix)
			}
		}
		if len(any) == 0 {
			return ""
		}
		all = append(all, "("+strings.Join(any, " OR ")+")")
	}
	return strings.Join(all, " AND ")
}

var (
	umlautDigraphs = strings.NewReplacer("ae", "a", "oe", "o", "ue", "u")
	sharpS         = strings.NewReplacer("ß", "ss")
	doubleS        = strings.NewReplacer("ss", "ß")
)

// wikiSpellings lets "kueche" find "Küche" and "strasse" find "Straße", and the other way round.
// (The index folds ü to u by itself.)
func wikiSpellings(w string) []string {
	list := []string{w}
	add := func(v string) {
		for _, have := range list {
			if have == v {
				return
			}
		}
		list = append(list, v)
	}
	for _, r := range []*strings.Replacer{umlautDigraphs, sharpS, doubleS} {
		for _, v := range append([]string(nil), list...) {
			add(r.Replace(v))
		}
	}
	return list
}

// ---- Events ----

// WikiEvent is the data of wiki.updated.
type WikiEvent struct {
	Path     string  `json:"path"`
	OldPath  *string `json:"old_path"`
	Revision string  `json:"revision"`
	Deleted  bool    `json:"deleted"`
	ActorID  int64   `json:"actor_id"`
}

// PublishWikiChanges tells everybody about the commits after a revision number: wiki.updated for
// each page whose text, title or path changed, and one wiki.tree_changed if tree is set.
func (s *Store) PublishWikiChanges(ctx context.Context, actorID, afterSeq int64, tree bool) error {
	if s.hub.Subscribers() == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.path, c.old_path, r.revision, c.change = 'deleted'
		FROM wiki_changes c JOIN wiki_revisions r ON r.seq = c.seq WHERE c.seq > ? ORDER BY c.seq, c.implied, c.path`, afterSeq)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		e := WikiEvent{ActorID: actorID}
		if err := rows.Scan(&e.Path, &e.OldPath, &e.Revision, &e.Deleted); err != nil {
			return err
		}
		s.hub.PublishToAll(events.WikiUpdated, e)
	}
	if tree {
		s.hub.PublishToAll(events.WikiTreeChanged, map[string]any{"actor_id": actorID})
	}
	return rows.Err()
}

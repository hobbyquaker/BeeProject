package wiki

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/events"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

type fixture struct {
	*testing.T
	*Service
	db   *sql.DB
	user *store.User
	ctx  context.Context
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	d := dbtest.Open(t)
	st := store.New(d, events.NewHub())
	f := &fixture{T: t, db: d, ctx: context.Background()}
	f.Service = New(filepath.Join(t.TempDir(), "wiki"), "https://bee.test", st, slog.New(slog.NewTextHandler(io.Discard, nil)), Remote{})
	u, err := st.User(f.ctx, d, dbtest.User(t, d, "Olga"))
	f.must(err)
	f.user = u
	return f
}

func (f *fixture) must(err error) {
	f.T.Helper()
	if err != nil {
		f.T.Fatal(err)
	}
}

func (f *fixture) create(parent, title, body string) *store.WikiPage {
	f.T.Helper()
	p, err := f.Create(f.ctx, f.user, parent, title, body)
	f.must(err)
	return p
}

func (f *fixture) save(p *store.WikiPage, title, body string) *store.WikiPage {
	f.T.Helper()
	n, _, err := f.Save(f.ctx, f.user, p.Path, Update{Title: &title, Body: &body, BaseRevision: p.Revision})
	f.must(err)
	return n
}

func (f *fixture) page(p string) *store.WikiPage {
	f.T.Helper()
	page, err := f.Page(f.ctx, p)
	f.must(err)
	return page
}

func (f *fixture) outline() string {
	f.T.Helper()
	tree, err := f.Tree(f.ctx)
	f.must(err)
	var write func(list []*store.WikiNode) string
	write = func(list []*store.WikiNode) string {
		var out []string
		for _, n := range list {
			s := slugOf(n.Path)
			if len(n.Children) > 0 {
				s += "(" + write(n.Children) + ")"
			}
			out = append(out, s)
		}
		return strings.Join(out, " ")
	}
	return write(tree)
}

func (f *fixture) wantOutline(want string) {
	f.T.Helper()
	if got := f.outline(); got != want {
		f.T.Fatalf("tree is %q, want %q", got, want)
	}
}

func (f *fixture) wantBody(p, want string) {
	f.T.Helper()
	if got := f.page(p).Body; got != want {
		f.T.Fatalf("%s is %q, want %q", p, got, want)
	}
}

func (f *fixture) gitOut(args ...string) string {
	f.T.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = f.dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.T.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// dump is the complete content of the index.
func (f *fixture) dump() string {
	f.T.Helper()
	var b strings.Builder
	for _, q := range []string{
		`SELECT head FROM wiki_index`, `SELECT * FROM wiki_revisions ORDER BY seq`, `SELECT * FROM wiki_pages ORDER BY id`,
		`SELECT * FROM wiki_changes ORDER BY seq, page_id`, `SELECT * FROM wiki_links ORDER BY page_id, target`,
		`SELECT rowid, title, body FROM wiki_fts ORDER BY rowid`, `SELECT rowid, title, body FROM wiki_fts_parts ORDER BY rowid`,
	} {
		rows, err := f.db.Query(q)
		f.must(err)
		cols, _ := rows.Columns()
		for rows.Next() {
			row := make([]any, len(cols))
			for i := range row {
				row[i] = new(any)
			}
			f.must(rows.Scan(row...))
			for _, v := range row {
				fmt.Fprintf(&b, "%v|", *v.(*any))
			}
			b.WriteString("\n")
		}
		f.must(rows.Err())
		rows.Close()
	}
	return b.String()
}

// checkRebuild compares the index with one built from nothing.
func (f *fixture) checkRebuild() {
	f.T.Helper()
	before := f.dump()
	f.must(f.store.ClearWikiIndex(f.ctx, f.db))
	f.current.Store(false)
	f.must(f.ready(f.ctx))
	if after := f.dump(); after != before {
		f.T.Fatalf("the rebuilt index differs.\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestNewWiki(t *testing.T) {
	f := newFixture(t)
	f.wantOutline("willkommen")
	if !strings.Contains(f.page("willkommen").Body, "Wiki") {
		t.Error("no welcome text")
	}
	f.must(f.Delete(f.ctx, f.user, "willkommen"))
	f.wantOutline("")
	// It does not come back.
	f.repo = nil
	f.current.Store(false)
	f.wantOutline("")
}

func TestForeignDirectoryIsLeftAlone(t *testing.T) {
	f := newFixture(t)
	f.must(os.MkdirAll(f.dir, 0o750))
	f.must(os.WriteFile(filepath.Join(f.dir, "important.txt"), []byte("x"), 0o600))
	if _, err := f.Tree(f.ctx); err == nil {
		t.Fatal("opened a directory that is no repository")
	}
	if entries, _ := os.ReadDir(f.dir); len(entries) != 1 {
		t.Error("the directory was touched")
	}
}

func TestRepositoryIsANormalOne(t *testing.T) {
	f := newFixture(t)
	f.create("", "Haus", "Siehe [Heizung](/wiki/haus/heizung).")
	f.create("haus", "Heizung", "")
	name, err := f.AddMedia(f.ctx, f.user, "Kessel im Keller.PNG", "png", []byte("pixels"))
	f.must(err)
	h := f.page("haus/heizung")
	f.save(h, "Heizung", "![Kessel]("+MediaURL(name)+")\n\n[zurück](https://bee.test/wiki/haus)")
	f.wantBody("haus/heizung", "![Kessel]("+MediaURL(name)+")\n\n[zurück](/wiki/haus)")

	f.gitOut("fsck", "--strict")
	clone := filepath.Join(t.TempDir(), "clone")
	f.gitOut("clone", "-q", f.dir, clone)
	for file, want := range map[string]string{
		"haus.md":         "# Haus\n\nSiehe [Heizung](haus/heizung.md).\n",
		"haus/heizung.md": "# Heizung\n\n![Kessel](../_media/" + name + ")\n\n[zurück](../haus.md)\n",
		".order":          "willkommen\nhaus\n",
		"haus/.order":     "heizung\n",
		"_media/" + name:  "pixels",
	} {
		got, err := os.ReadFile(filepath.Join(clone, file))
		if err != nil || string(got) != want {
			t.Errorf("%s: %q, %v", file, got, err)
		}
	}
	if !strings.HasPrefix(name, "kessel-im-keller-") {
		t.Errorf("name %s", name)
	}
	log := f.gitOut("log", "--format=%an <%ae>: %s")
	want := "Olga <olga@example.test>: Edit \"Heizung\"\nOlga <olga@example.test>: Upload Kessel im Keller.PNG\n" +
		"Olga <olga@example.test>: Create \"Heizung\"\nOlga <olga@example.test>: Create \"Haus\"\nBeeProject <beeproject@localhost>: Create the wiki\n"
	if log != want {
		t.Errorf("log:\n%s", log)
	}
	// The same file again is not another commit.
	again, err := f.AddMedia(f.ctx, f.user, "Kessel im Keller.PNG", "png", []byte("pixels"))
	f.must(err)
	if again != name || f.gitOut("rev-list", "--count", "HEAD") != "5\n" {
		t.Error("the same upload was committed twice")
	}
	f.checkRebuild()
}

func TestSaveMergesOrConflicts(t *testing.T) {
	f := newFixture(t)
	base := f.create("", "Liste", "eins\n\nzwei\n\ndrei")
	f.save(base, "Liste", "EINS\n\nzwei\n\ndrei")

	body := "eins\n\nzwei\n\nDREI"
	got, merged, err := f.Save(f.ctx, f.user, "liste", Update{Body: &body, BaseRevision: base.Revision})
	f.must(err)
	if got.Body != "EINS\n\nzwei\n\nDREI" || !merged {
		t.Fatalf("%q, merged %v", got.Body, merged)
	}

	body = "ZWEITES eins\n\nzwei\n\ndrei"
	_, _, err = f.Save(f.ctx, f.user, "liste", Update{Body: &body, BaseRevision: base.Revision})
	var conflict *ConflictError
	if !errors.As(err, &conflict) || conflict.Current.Body != got.Body || conflict.Current.Revision != got.Revision {
		t.Fatalf("got %v", err)
	}
	f.wantBody("liste", got.Body)

	// Title against text: both survive.
	title := "Einkaufsliste"
	renamed, _, err := f.Save(f.ctx, f.user, "liste", Update{Title: &title, BaseRevision: base.Revision})
	f.must(err)
	if renamed.Path != "einkaufsliste" || renamed.Body != got.Body {
		t.Fatalf("%+v", renamed)
	}
	// The other one still has the old path open, and an unknown base is a conflict, not a loss.
	body = got.Body + "\n\nvier"
	p, _, err := f.Save(f.ctx, f.user, "liste", Update{Body: &body, BaseRevision: got.Revision})
	f.must(err)
	if p.Path != "einkaufsliste" || p.Body != body || p.Title != title {
		t.Fatalf("%+v", p)
	}
	if _, _, err := f.Save(f.ctx, f.user, "liste", Update{Body: &body, BaseRevision: strings.Repeat("0", 40)}); !errors.As(err, &conflict) {
		t.Fatalf("got %v", err)
	}
	// No change, no commit.
	same := f.save(p, p.Title, p.Body)
	if same.Revision != p.Revision {
		t.Error("saving without a change made a commit")
	}
	// Deleted while someone was writing.
	f.must(f.Delete(f.ctx, f.user, p.Path))
	if _, _, err := f.Save(f.ctx, f.user, p.Path, Update{Body: &body, BaseRevision: p.Revision}); !errors.As(err, &conflict) || conflict.Current != nil {
		t.Fatalf("got %v", err)
	}
	if _, _, err := f.Save(f.ctx, f.user, "nie-da", Update{Body: &body, BaseRevision: p.Revision}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	f.checkRebuild()
}

// While A writes, a page A's text links to is renamed. That must not get in A's way.
func TestLinkMaintenanceIsNoConflict(t *testing.T) {
	f := newFixture(t)
	target := f.create("", "Alt", "")
	base := f.create("", "Text", "siehe [a](/wiki/alt)")
	f.save(target, "Neu", "")
	f.wantBody("text", "siehe [a](/wiki/neu)")
	f.create("", "Alt", "eine andere Seite") // even if the old path is in use again
	got := f.save(base, "Text", "bitte siehe [a](/wiki/alt)")
	if got.Body != "bitte siehe [a](/wiki/neu)" {
		t.Fatalf("%q", got.Body)
	}
}

func TestConcurrentSaves(t *testing.T) {
	f := newFixture(t)
	const n = 12
	var text []string
	for i := range n {
		text = append(text, fmt.Sprintf("Zeile %d", i), "")
	}
	base := f.create("", "Alle", strings.Join(text, "\n"))
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			mine := append([]string(nil), text...)
			mine[2*i] += " bearbeitet"
			body := strings.Join(mine, "\n")
			if _, _, err := f.Save(f.ctx, f.user, "alle", Update{Body: &body, BaseRevision: base.Revision}); err != nil {
				t.Error(err)
			}
			if _, err := f.Create(f.ctx, f.user, "", "Neu", ""); err != nil {
				t.Error(err)
			}
			if _, err := f.Tree(f.ctx); err != nil {
				t.Error(err)
			}
			if _, err := f.PageAt(f.ctx, "alle", base.Revision); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := strings.Count(f.page("alle").Body, "bearbeitet"); got != n {
		t.Errorf("%d of %d edits survived", got, n)
	}
	if got := len(strings.Fields(f.outline())); got != n+2 {
		t.Errorf("%d pages", got)
	}
	f.checkRebuild()
}

func TestMoveAndRename(t *testing.T) {
	f := newFixture(t)
	f.must(f.Delete(f.ctx, f.user, "willkommen"))
	f.create("", "Haus", "[Wartung](/wiki/haus/heizung/wartung) `[x](/wiki/haus/heizung)`")
	f.create("", "Technik", "")
	f.create("haus", "Heizung", "[hoch](/wiki/haus), [runter](/wiki/haus/heizung/wartung#jahr)")
	f.create("haus/heizung", "Wartung", "[Heizung](/wiki/haus/heizung)")
	f.create("haus", "Dach", "")
	f.create("haus", "Keller", "")
	f.wantOutline("haus(heizung(wartung) dach keller) technik")

	got, err := f.Move(f.ctx, f.user, "haus/heizung", "technik", "")
	f.must(err)
	if got.Path != "technik/heizung" {
		t.Fatal(got.Path)
	}
	f.wantOutline("haus(dach keller) technik(heizung(wartung))")
	f.wantBody("haus", "[Wartung](/wiki/technik/heizung/wartung) `[x](/wiki/haus/heizung)`")
	f.wantBody("technik/heizung", "[hoch](/wiki/haus), [runter](/wiki/technik/heizung/wartung#jahr)")
	f.wantBody("technik/heizung/wartung", "[Heizung](/wiki/technik/heizung)")

	// Order.
	_, err = f.Move(f.ctx, f.user, "haus/keller", "haus", "haus/dach")
	f.must(err)
	f.wantOutline("haus(keller dach) technik(heizung(wartung))")
	_, err = f.Move(f.ctx, f.user, "haus/keller", "", "technik")
	f.must(err)
	f.wantOutline("haus(dach) keller technik(heizung(wartung))")

	// A rename keeps the place, and the old path keeps leading to the page.
	h := f.page("technik/heizung")
	r := f.save(h, "Wärmepumpe", h.Body)
	f.save(f.page("haus"), "Das Haus", "x")
	f.wantOutline("das-haus(dach) keller technik(waermepumpe(wartung))")
	if r.Path != "technik/waermepumpe" {
		t.Fatal(r.Path)
	}
	for _, old := range []string{"haus/heizung/wartung", "technik/heizung/wartung"} {
		if p := f.page(old).Path; p != "technik/waermepumpe/wartung" {
			t.Errorf("%s leads to %s", old, p)
		}
	}
	// A new page takes the path over.
	f.create("technik", "Heizung", "neu")
	f.wantBody("technik/heizung", "neu")

	hist, err := f.History(f.ctx, "technik/waermepumpe", "", 50)
	f.must(err)
	var log []string
	for _, h := range hist {
		log = append(log, h.Change+" "+h.Path)
	}
	if got := strings.Join(log, ", "); got != "changed technik/waermepumpe, moved technik/waermepumpe, moved technik/heizung, added haus/heizung" {
		t.Errorf("history: %s", got)
	}
	old, err := f.PageAt(f.ctx, "technik/waermepumpe", hist[len(hist)-1].Revision)
	f.must(err)
	if old.Path != "haus/heizung" || !strings.Contains(old.Body, "/wiki/haus/heizung/wartung#jahr") {
		t.Errorf("%+v", old)
	}

	for _, bad := range [][2]string{{"technik/waermepumpe", ""}, {"technik/waermepumpe/wartung", ""}, {"nix", ""}, {"", "technik/heizung"}} {
		var input *InputError
		if _, err := f.Move(f.ctx, f.user, "technik/waermepumpe", bad[0], bad[1]); !errors.As(err, &input) {
			t.Errorf("move to %v: %v", bad, err)
		}
	}
	f.gitOut("fsck", "--strict")
	f.checkRebuild()
}

func TestTitleLinks(t *testing.T) {
	f := newFixture(t)
	f.create("", "Garten", "")
	p := f.create("", "Text", "[[garten]], [[Garten|draußen]], [[Teich]], `[[Garten]]`")
	if want := "[garten](/wiki/garten), [draußen](/wiki/garten), [[Teich]], `[[Garten]]`"; p.Body != want {
		t.Fatalf("%q", p.Body)
	}
	f.create("garten", "Teich", "") // now it exists
	f.wantBody("text", "[garten](/wiki/garten), [draußen](/wiki/garten), [Teich](/wiki/garten/teich), `[[Garten]]`")
	if b := f.page("garten/teich").Backlinks; len(b) != 1 || b[0].Path != "text" {
		t.Errorf("backlinks %v", b)
	}
	if b := f.page("garten/teich").Breadcrumbs; len(b) != 1 || b[0].Title != "Garten" {
		t.Errorf("breadcrumbs %v", b)
	}
	f.checkRebuild()
}

func TestRestore(t *testing.T) {
	f := newFixture(t)
	f.must(f.Delete(f.ctx, f.user, "willkommen"))
	v1 := f.create("", "Haus", "erste Fassung")
	f.create("haus", "Dach", "[Rinne](/wiki/haus/dach/rinne)")
	f.create("haus/dach", "Rinne", "Zink")
	f.create("haus", "Keller", "")
	f.save(v1, "Das Haus", "zweite Fassung")
	f.wantOutline("das-haus(dach(rinne) keller)")

	r, err := f.Restore(f.ctx, f.user, "das-haus", v1.Revision)
	f.must(err)
	if r.Path != "haus" || r.Title != "Haus" || r.Body != "erste Fassung" {
		t.Fatalf("%+v", r)
	}
	f.wantOutline("haus(dach(rinne) keller)")

	// Delete and bring back, by the commit that deleted it, with the page below it.
	f.must(f.Delete(f.ctx, f.user, "haus/dach"))
	f.wantOutline("haus(keller)")
	recent, err := f.RecentChanges(f.ctx, "", 1)
	f.must(err)
	if c := recent[0]; len(c.Pages) != 1 || c.Pages[0].Change != "deleted" || c.Pages[0].Path != "haus/dach" ||
		c.Revision.Message != `Delete "Dach" and the page below it` {
		t.Fatalf("%+v", recent)
	}
	deletion := recent[0].Revision.Revision
	r, err = f.Restore(f.ctx, f.user, "haus/dach", deletion)
	f.must(err)
	f.wantOutline("haus(keller dach(rinne))")
	f.wantBody("haus/dach/rinne", "Zink")
	hist, err := f.History(f.ctx, "haus/dach", "", 50)
	f.must(err)
	if hist[0].Change != "added" || hist[1].Change != "deleted" || len(hist) < 4 {
		t.Errorf("history does not go on: %+v", hist)
	}

	// Deleted with its parent and restored alone: it goes to what is left; a taken path is avoided.
	f.must(f.Delete(f.ctx, f.user, "haus/dach"))
	recent, err = f.RecentChanges(f.ctx, "", 1)
	f.must(err)
	f.create("haus", "Dach", "ein anderes")
	r, err = f.Restore(f.ctx, f.user, "haus/dach", recent[0].Revision.Revision)
	f.must(err)
	if r.Path != "haus/dach-2" || r.Body != "[Rinne](/wiki/haus/dach-2/rinne)" {
		t.Fatalf("%+v", r)
	}
	f.wantOutline("haus(keller dach dach-2(rinne))")
	f.must(f.Delete(f.ctx, f.user, "haus/dach-2"))
	r, err = f.Restore(f.ctx, f.user, "haus/dach-2/rinne", r.Revision)
	f.must(err)
	if r.Path != "haus/rinne" || r.Body != "Zink" {
		t.Fatalf("%+v", r)
	}
	f.checkRebuild()
}

func TestDiff(t *testing.T) {
	f := newFixture(t)
	a := f.create("", "Seite", "alt")
	b := f.save(a, "Seite", "neu")
	c := f.save(b, "Neue Seite", "neuer")
	d, err := f.Diff(f.ctx, "neue-seite", a.Revision, c.Revision)
	f.must(err)
	if d.Old != "alt" || d.New != "neuer" || d.OldTitle != "Seite" || d.NewTitle != "Neue Seite" {
		t.Errorf("%+v", d)
	}
	d, err = f.Diff(f.ctx, "neue-seite", "", b.Revision)
	f.must(err)
	if d.Old != "alt" || d.New != "neu" || d.From.Revision != a.Revision {
		t.Errorf("%+v", d)
	}
	d, err = f.Diff(f.ctx, "neue-seite", "", a.Revision)
	f.must(err)
	if d.Old != "" || d.New != "alt" || d.From != nil {
		t.Errorf("%+v", d)
	}
}

func TestSearch(t *testing.T) {
	f := newFixture(t)
	f.create("", "Küche", "Die Fußbodenheizung in der Straße ist undicht. <script>")
	f.create("", "Bad", "Neue Armaturen aus der [Küche](/wiki/kueche)")
	for query, want := range map[string]string{
		"küche": "kueche bad", "KÜCH": "kueche bad", "kuche": "kueche bad", "kueche": "kueche bad", "heizung": "kueche",
		"strasse": "kueche", "Straße undicht": "kueche", "armatur küche": "bad", "gibtsnicht": "", "\"*(": "", "": "", "wiki/kueche": "",
		"NEAR(a b)": "", "neue": "bad",
	} {
		hits, err := f.Search(f.ctx, query, 10)
		if err != nil {
			t.Errorf("%q: %v", query, err)
		}
		var got []string
		for _, h := range hits {
			got = append(got, h.Path)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q finds %v, want %q", query, got, want)
		}
	}
	hits, err := f.Search(f.ctx, "undicht", 10)
	f.must(err)
	if !strings.Contains(hits[0].Snippet, "\x02undicht\x03") {
		t.Errorf("snippet %q", hits[0].Snippet)
	}
}

// A crash after the commit but before the index was written, and one before the commit.
func TestCrash(t *testing.T) {
	f := newFixture(t)
	f.create("", "Haus", "")
	before := f.dump()
	head, err := f.repo.head()
	f.must(err)
	files, err := f.repo.snapshotAt(head)
	f.must(err)
	blob, err := f.repo.addBlob(renderFile("Haus", "neu"))
	f.must(err)
	files["haus.md"] = blob
	f.repo.dir = filepath.Join(t.TempDir(), "gone") // the branch cannot be written
	if _, err := f.repo.commit(head, files, "Edit\n", systemAuthor); err == nil {
		t.Fatal("no error")
	}
	f.repo = nil
	f.current.Store(false)
	f.must(f.ready(f.ctx))
	if f.dump() != before {
		t.Error("an unfinished commit is visible")
	}
	_, err = f.repo.commit(head, files, "Edit\n", systemAuthor)
	f.must(err)
	f.repo = nil
	f.current.Store(false)
	f.wantBody("haus", "neu")
	f.checkRebuild()
}

// Random changes: the index must equal a rebuilt one, the repository stay sound.
func TestRandomChanges(t *testing.T) {
	f := newFixture(t)
	rnd := rand.New(rand.NewSource(3))
	titles := []string{"Haus", "Garten", "Küche", "Bad", "Dach", "History"}
	var revisions, everUsed []string
	for i := range 150 {
		refs, err := f.store.WikiTitles(f.ctx, f.db)
		f.must(err)
		pick := func() string {
			if len(refs) == 0 || rnd.Intn(6) == 0 {
				return ""
			}
			return refs[rnd.Intn(len(refs))].Path
		}
		title := titles[rnd.Intn(len(titles))]
		body := fmt.Sprintf("Nr. %d [x](/wiki/%s) [[%s]]", i, pick(), titles[rnd.Intn(len(titles))])
		target := pick()
		var input *InputError
		switch op := rnd.Intn(10); {
		case op < 4 || target == "":
			p := f.create(target, title, body)
			revisions, everUsed = append(revisions, p.Revision), append(everUsed, p.Path)
		case op < 6:
			p := f.save(f.page(target), title, body)
			revisions, everUsed = append(revisions, p.Revision), append(everUsed, p.Path)
		case op < 8:
			if _, err := f.Move(f.ctx, f.user, target, pick(), ""); err != nil && !errors.As(err, &input) {
				t.Fatal(err)
			}
		case op == 8:
			f.must(f.Delete(f.ctx, f.user, target))
		default:
			_, err := f.Restore(f.ctx, f.user, everUsed[rnd.Intn(len(everUsed))], revisions[rnd.Intn(len(revisions))])
			if err != nil && !errors.As(err, &input) && !errors.Is(err, store.ErrNotFound) {
				t.Fatal(err)
			}
		}
	}
	f.checkRebuild()
	f.gitOut("fsck", "--strict")
}

package api

import (
	"net/url"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/store"
)

func TestWikiNeedsASession(t *testing.T) {
	env := newTestEnv(t)
	nobody := env.anonymous()
	for _, p := range []string{"/wiki/tree", "/wiki/pages/willkommen", "/wiki/pages/willkommen/history", "/wiki/history",
		"/wiki/search?q=x", "/wiki/export?subtree=true", "/wiki/mirror", "/wiki/media/x-1.png"} {
		nobody.get(p).fail(t, 401, "unauthorized")
	}
	nobody.post("/wiki/pages", map[string]any{"title": "x"}).fail(t, 401, "unauthorized")
	nobody.put("/wiki/pages/willkommen", map[string]any{"body": "x"}).fail(t, 401, "unauthorized")
	nobody.delete("/wiki/pages/willkommen").fail(t, 401, "unauthorized")
	nobody.upload("/wiki/media", nil, "a.png", pngFile).fail(t, 401, "unauthorized")
}

var pngFile = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

func TestWikiPages(t *testing.T) {
	env := newTestEnv(t)
	olga, udo := env.user("Olga"), env.user("Udo")

	var tree []store.WikiNode
	olga.get("/wiki/tree").ok(t, 200, &tree)
	if len(tree) != 1 || tree[0].Path != "willkommen" || tree[0].Children == nil {
		t.Fatalf("%+v", tree)
	}
	tap := udo.listen()
	var haus, heizung store.WikiPage
	olga.post("/wiki/pages", map[string]any{"parent_path": "", "title": "Haus", "body": "[Heizung](/wiki/haus/heizung)"}).ok(t, 201, &haus)
	if d := tap.expect(t, "wiki.updated"); d["path"] != "haus" || d["revision"] != haus.Revision || d["actor_id"] != float64(olga.ID) {
		t.Errorf("event %v", d)
	}
	tap.expect(t, "wiki.tree_changed")
	olga.post("/wiki/pages", map[string]any{"parent_path": "haus", "title": "Heizung", "body": "eins\n\nzwei\n\ndrei"}).ok(t, 201, &heizung)
	if heizung.Path != "haus/heizung" || heizung.UpdatedBy == nil || heizung.UpdatedBy.ID != olga.ID ||
		len(heizung.Breadcrumbs) != 1 || len(heizung.Backlinks) != 1 {
		t.Fatalf("%+v", heizung)
	}
	tap.all()

	// Two people at once: merged, then a conflict.
	type saved struct {
		store.WikiPage
		Merged bool `json:"merged"`
	}
	var a, b saved
	olga.put("/wiki/pages/haus/heizung", map[string]any{"body": "EINS\n\nzwei\n\ndrei", "base_revision": heizung.Revision}).ok(t, 200, &a)
	tap.expect(t, "wiki.updated")
	tap.none(t)
	udo.put("/wiki/pages/haus/heizung", map[string]any{"body": "eins\n\nzwei\n\nDREI", "base_revision": heizung.Revision, "message": "Druck ergänzt"}).ok(t, 200, &b)
	if a.Merged || !b.Merged || b.Body != "EINS\n\nzwei\n\nDREI" {
		t.Errorf("%+v %+v", a, b)
	}
	resp := udo.put("/wiki/pages/haus/heizung", map[string]any{"body": "uno", "base_revision": heizung.Revision})
	resp.fail(t, 409, "conflict")
	var conflict struct {
		Current *store.WikiPage `json:"current"`
	}
	resp.ok(t, 409, &conflict)
	if conflict.Current == nil || conflict.Current.Revision != b.Revision || conflict.Current.Body != b.Body {
		t.Errorf("%+v", conflict.Current)
	}
	olga.put("/wiki/pages/haus/heizung", map[string]any{"body": "x"}).fail(t, 422, "validation")
	olga.put("/wiki/pages/nix", map[string]any{"body": "x", "base_revision": heizung.Revision}).fail(t, 404, "not_found")

	var history []store.WikiPageRevision
	olga.get("/wiki/pages/haus/heizung/history").ok(t, 200, &history)
	if len(history) != 3 || history[0].Message != "Druck ergänzt" || history[0].Automatic || !history[1].Automatic || history[0].Author.ID != udo.ID {
		t.Fatalf("%+v", history)
	}
	olga.get("/wiki/pages/haus/heizung/history?limit=1&before="+history[1].Revision).ok(t, 200, &history)
	if len(history) != 1 || history[0].Revision != heizung.Revision {
		t.Fatalf("%+v", history)
	}
	var old store.WikiPage
	olga.get("/wiki/pages/haus/heizung?revision="+heizung.Revision).ok(t, 200, &old)
	if old.Body != heizung.Body {
		t.Errorf("%+v", old)
	}
	olga.get("/wiki/pages/haus/heizung?revision=abc").fail(t, 422, "validation")
	var diff struct{ Old, New string }
	olga.get("/wiki/pages/haus/heizung/diff?from="+heizung.Revision+"&to="+a.Revision).ok(t, 200, &diff)
	if diff.Old != heizung.Body || diff.New != a.Body {
		t.Errorf("%+v", diff)
	}
	var restored store.WikiPage
	olga.post("/wiki/pages/haus/heizung/restore", map[string]any{"revision": heizung.Revision}).ok(t, 200, &restored)
	if restored.Body != heizung.Body {
		t.Errorf("%+v", restored)
	}

	// Move, rename, export, delete.
	tap.all()
	var moved store.WikiPage
	olga.post("/wiki/pages/haus/heizung/move", map[string]any{"parent_path": "", "before_path": "haus"}).ok(t, 200, &moved)
	if moved.Path != "heizung" {
		t.Errorf("%+v", moved)
	}
	if d := tap.expect(t, "wiki.updated"); d["path"] != "heizung" || d["old_path"] != "haus/heizung" {
		t.Errorf("event %v", d)
	}
	if d := tap.expect(t, "wiki.updated"); d["path"] != "haus" || d["old_path"] != nil {
		t.Errorf("event %v", d)
	}
	tap.expect(t, "wiki.tree_changed")
	olga.post("/wiki/pages/heizung/move", map[string]any{"parent_path": "heizung"}).fail(t, 422, "validation")
	olga.post("/wiki/pages/heizung/move", map[string]any{}).fail(t, 422, "validation")
	olga.post("/wiki/pages/heizung/explode", map[string]any{}).fail(t, 404, "not_found")
	olga.get("/wiki/pages/haus/heizung").ok(t, 200, &moved) // the old path
	if moved.Path != "heizung" {
		t.Errorf("%+v", moved)
	}
	var pages []store.WikiPage
	olga.get("/wiki/export?subtree=true").ok(t, 200, &pages)
	if len(pages) != 3 || pages[1].Path != "heizung" {
		t.Errorf("%+v", pages)
	}
	olga.get("/wiki/export?path=haus").ok(t, 200, &pages)
	if len(pages) != 1 || pages[0].Body != "[Heizung](/wiki/heizung)" {
		t.Errorf("%+v", pages)
	}
	olga.get("/wiki/export").fail(t, 400, "bad_request")
	tap.all()
	olga.delete("/wiki/pages/heizung").ok(t, 204, nil)
	if d := tap.expect(t, "wiki.updated"); d["deleted"] != true {
		t.Errorf("event %v", d)
	}
	olga.delete("/wiki/pages/heizung").fail(t, 404, "not_found")
	olga.get("/wiki/pages/heizung").fail(t, 404, "not_found")
	olga.get("/wiki/pages/..%2Fx").fail(t, 404, "not_found")
	resp = olga.put("/wiki/pages/heizung", map[string]any{"body": "mein Text", "base_revision": restored.Revision})
	resp.fail(t, 409, "conflict")
	if !strings.Contains(resp.Body.String(), `"current":null`) {
		t.Error(resp.Body.String())
	}

	var recent []store.WikiCommitChanges
	olga.get("/wiki/history?limit=2").ok(t, 200, &recent)
	if len(recent) != 2 || recent[0].Pages[0].Change != "deleted" || recent[1].Pages[0].Change != "moved" || len(recent[1].Pages) != 1 {
		t.Errorf("%+v", recent)
	}
	var hits []store.WikiHit
	olga.get("/wiki/search?q="+url.QueryEscape("übersetz heiz")).ok(t, 200, &hits)
	olga.get("/wiki/search?q=heiz").ok(t, 200, &hits)
	if len(hits) != 1 || hits[0].Path != "haus" {
		t.Errorf("%+v", hits)
	}
	olga.get("/wiki/mirror").ok(t, 200, nil)
	olga.post("/wiki/pages", map[string]any{"title": " "}).fail(t, 422, "validation")
	olga.post("/wiki/pages", map[string]any{"title": "x", "parent_path": "nix"}).fail(t, 422, "validation")
}

func TestWikiMedia(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	var up struct {
		URL         string `json:"url"`
		Filename    string `json:"filename"`
		ContentType string `json:"content_type"`
		Size        int    `json:"size"`
		IsImage     bool   `json:"is_image"`
	}
	olga.upload("/wiki/media", nil, "Kessel (neu).jpeg", pngFile).ok(t, 201, &up)
	if !up.IsImage || !strings.HasSuffix(up.URL, ".png") || !strings.HasPrefix(up.URL, "/api/v1/wiki/media/kessel-neu-") || up.Filename != "Kessel (neu).jpeg" {
		t.Fatalf("%+v", up)
	}
	r := olga.get(up.URL).ok(t, 200, nil)
	if r.Body.String() != string(pngFile) || r.Header().Get("Content-Type") != "image/png" ||
		!strings.HasPrefix(r.Header().Get("Content-Disposition"), "inline") {
		t.Errorf("%v", r.Header())
	}
	if r := olga.request("GET", up.URL, nil, map[string]string{"If-None-Match": r.Header().Get("ETag")}); r.Code != 304 {
		t.Errorf("status %d", r.Code)
	}
	// A page posing as an image is neither shown nor called one.
	olga.upload("/wiki/media", nil, "bild.png", []byte("<html><script>alert(1)</script>")).ok(t, 201, &up)
	r = olga.get(up.URL).ok(t, 200, nil)
	if up.IsImage || !strings.HasSuffix(up.URL, ".bin") || r.Header().Get("Content-Type") != "application/octet-stream" ||
		!strings.HasPrefix(r.Header().Get("Content-Disposition"), "attachment") || r.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("%+v %v", up, r.Header())
	}
	olga.upload("/wiki/media", nil, "../../etc/passwd", []byte("x")).ok(t, 201, &up)
	if !strings.HasPrefix(up.URL, "/api/v1/wiki/media/passwd-") {
		t.Errorf("%+v", up)
	}
	olga.upload("/wiki/media", nil, "gross.pdf", make([]byte, 1<<20+1)).fail(t, 413, "too_large")
	olga.upload("/wiki/media", nil, "leer.pdf", nil).fail(t, 422, "validation")
	olga.get("/wiki/media/nix-123.png").fail(t, 404, "not_found")
	olga.get("/wiki/media/..%2Fwillkommen.md").fail(t, 404, "not_found")
	var recent []store.WikiCommitChanges
	olga.get("/wiki/history").ok(t, 200, &recent)
	if len(recent) != 1 { // uploads alone are no page changes
		t.Errorf("%+v", recent)
	}
}

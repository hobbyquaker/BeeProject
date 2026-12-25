package api

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/docs"
)

func TestGuide(t *testing.T) {
	get := func(path, etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("If-None-Match", etag)
		w := httptest.NewRecorder()
		handleGuide(w, r)
		return w
	}
	for _, language := range []string{"de", "en"} {
		w := get("/guide/"+language+"/README.md", "")
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Body.String(), "# ") ||
			w.Header().Get("Content-Type") != "text/markdown; charset=utf-8" {
			t.Errorf("%s: %d %v", language, w.Code, w.Header())
		}
		if again := get("/guide/"+language+"/README.md", w.Header().Get("ETag")); again.Code != http.StatusNotModified {
			t.Errorf("%s again: %d", language, again.Code)
		}
	}
	pictures, err := fs.Glob(docs.Guide, "guide/*/img/*.webp")
	if err != nil || len(pictures) == 0 {
		t.Fatalf("no pictures: %v", err)
	}
	if w := get("/"+pictures[0], ""); w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/webp" {
		t.Errorf("%s: %d %v", pictures[0], w.Code, w.Header())
	}
	for _, path := range []string{"/guide/", "/guide/de", "/guide/de/img/", "/guide/de/none.md", "/guide/../overview.md", "/guide/fr/README.md"} {
		if w := get(path, ""); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

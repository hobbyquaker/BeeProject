package licenses

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestText(t *testing.T) {
	for _, want := range []string{
		"GNU AFFERO GENERAL PUBLIC LICENSE", "\nGo standard library and runtime (Go module)\n", "\nmodernc.org/sqlite v",
		"\nsvelte 5", "\ntailwindcss 4", "SIL OPEN FONT LICENSE", "Copyright 2022 The Figtree Project Authors",
	} {
		if !strings.Contains(Text, want) {
			t.Errorf("missing: %q", want)
		}
	}
}

func TestServe(t *testing.T) {
	get := func(etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/licenses.txt", nil)
		r.Header.Set("If-None-Match", etag)
		w := httptest.NewRecorder()
		Serve(w, r)
		return w
	}
	w := get("")
	if w.Code != http.StatusOK || w.Body.String() != Text || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	if w := get(w.Header().Get("ETag")); w.Code != http.StatusNotModified {
		t.Errorf("again: %d", w.Code)
	}
}

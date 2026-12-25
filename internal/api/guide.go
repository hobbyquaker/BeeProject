package api

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/hobbyquaker/BeeProject/docs"
)

// handleGuide serves the files of the illustrated guide (docs/guide), which the interface shows
// under "Help": /guide/{language}/{page}.md and /guide/{language}/img/{picture}.webp. They hold
// nothing of the instance's data, so they are public, like the licences.
func handleGuide(w http.ResponseWriter, r *http.Request) {
	name := path.Clean(strings.TrimPrefix(r.URL.Path, "/"))
	content, err := fs.ReadFile(docs.Guide, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(name, ".md") {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "image/webp")
	}
	// The names stay when the content changes with a new version: ask every time, send it once.
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(content))[:18]+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
}

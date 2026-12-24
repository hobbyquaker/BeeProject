package api

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
	"github.com/hobbyquaker/BeeProject/internal/wiki"
)

// The wiki (docs/api.md, Wiki). Every signed-in user may read and write.
//
// A page's path has slashes, so the actions on a page (history, diff, move, restore) are
// recognized by the last segment here and not by the router; no page can have such a name.
func (a *API) registerWikiRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /wiki/tree", a.wikiRoute(a.wikiTree))
	a.route(mux, "GET /wiki/pages/{path...}", a.wikiRoute(a.wikiRead))
	a.route(mux, "POST /wiki/pages", a.wikiRoute(a.createWikiPage))
	a.route(mux, "PUT /wiki/pages/{path...}", a.wikiRoute(a.saveWikiPage))
	a.route(mux, "POST /wiki/pages/{path...}", a.wikiRoute(a.wikiAction))
	a.route(mux, "DELETE /wiki/pages/{path...}", a.wikiRoute(a.deleteWikiPage))
	a.route(mux, "GET /wiki/history", a.wikiRoute(a.wikiRecentChanges))
	a.route(mux, "GET /wiki/search", a.wikiRoute(a.searchWiki))
	a.route(mux, "GET /wiki/export", a.wikiRoute(a.exportWiki))
	a.route(mux, "GET /wiki/mirror", a.wikiRoute(a.wikiMirror))
	a.route(mux, "POST /wiki/media", a.wikiRoute(a.uploadWikiMedia))
	a.route(mux, "GET /wiki/media/{name}", a.wikiRoute(a.serveWikiMedia))
}

// wikiRoute translates the errors of the wiki.
func (a *API) wikiRoute(h HandlerFunc) HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		err := h(w, r)
		var input *wiki.InputError
		if errors.As(err, &input) {
			return httpx.Invalid(input.Field, input.Message)
		}
		var conflict *wiki.ConflictError
		if errors.As(err, &conflict) {
			// The error envelope as everywhere, plus what the client needs to show both versions.
			httpx.WriteJSON(w, http.StatusConflict, map[string]any{
				"error":   httpx.Conflict("%s", conflict.Error()),
				"current": conflict.Current,
			})
			return nil
		}
		return err
	}
}

// wikiPath checks a path of a page that comes from a request.
func wikiPath(p string) (string, error) {
	if !wiki.ValidPath(p) {
		return "", httpx.NotFound("not found")
	}
	return p, nil
}

func (a *API) wikiTree(w http.ResponseWriter, r *http.Request) error {
	tree, err := a.wiki.Tree(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, tree)
	return nil
}

func (a *API) wikiRead(w http.ResponseWriter, r *http.Request) error {
	full := r.PathValue("path")
	query := r.URL.Query()
	if p, ok := strings.CutSuffix(full, "/history"); ok {
		return a.wikiPageHistory(w, r, p)
	}
	if p, ok := strings.CutSuffix(full, "/diff"); ok {
		p, err := wikiPath(p)
		if err != nil {
			return err
		}
		diff, err := a.wiki.Diff(r.Context(), p, query.Get("from"), query.Get("to"))
		if err != nil {
			return err
		}
		httpx.WriteJSON(w, http.StatusOK, diff)
		return nil
	}
	p, err := wikiPath(full)
	if err != nil {
		return err
	}
	var page *store.WikiPage
	if rev := query.Get("revision"); rev != "" {
		page, err = a.wiki.PageAt(r.Context(), p, rev)
	} else {
		page, err = a.wiki.Page(r.Context(), p)
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (a *API) wikiPageHistory(w http.ResponseWriter, r *http.Request, p string) error {
	p, err := wikiPath(p)
	if err != nil {
		return err
	}
	limit, err := httpx.QueryInt(r, "limit", 50, 1, 200)
	if err != nil {
		return err
	}
	list, err := a.wiki.History(r.Context(), p, r.URL.Query().Get("before"), limit)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) wikiRecentChanges(w http.ResponseWriter, r *http.Request) error {
	limit, err := httpx.QueryInt(r, "limit", 50, 1, 200)
	if err != nil {
		return err
	}
	list, err := a.wiki.RecentChanges(r.Context(), r.URL.Query().Get("before"), limit)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) createWikiPage(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		ParentPath string `json:"parent_path"`
		Title      string `json:"title"`
		Body       string `json:"body"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	page, err := a.wiki.Create(r.Context(), currentUser(r), in.ParentPath, in.Title, in.Body)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, page)
	return nil
}

func (a *API) saveWikiPage(w http.ResponseWriter, r *http.Request) error {
	p, err := wikiPath(r.PathValue("path"))
	if err != nil {
		return err
	}
	var in struct {
		Title        *string `json:"title"`
		Body         *string `json:"body"`
		BaseRevision string  `json:"base_revision"`
		Message      string  `json:"message"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	v.Check(in.BaseRevision != "", "base_revision", "is required")
	v.Check(len([]rune(in.Message)) <= 200, "message", "must not be longer than 200 characters")
	if err := v.Err(); err != nil {
		return err
	}
	page, merged, err := a.wiki.Save(r.Context(), currentUser(r), p, wiki.Update{
		Title: in.Title, Body: in.Body, BaseRevision: in.BaseRevision, Message: in.Message,
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		*store.WikiPage
		Merged bool `json:"merged"`
	}{page, merged})
	return nil
}

// wikiAction handles POST …/move and …/restore.
func (a *API) wikiAction(w http.ResponseWriter, r *http.Request) error {
	full := r.PathValue("path")
	var page *store.WikiPage
	if p, ok := strings.CutSuffix(full, "/move"); ok {
		p, err := wikiPath(p)
		if err != nil {
			return err
		}
		var in struct {
			ParentPath *string `json:"parent_path"`
			BeforePath *string `json:"before_path"`
		}
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		if in.ParentPath == nil {
			return httpx.Invalid("parent_path", "is required (empty for the top level)")
		}
		before := ""
		if in.BeforePath != nil {
			before = *in.BeforePath
		}
		if page, err = a.wiki.Move(r.Context(), currentUser(r), p, *in.ParentPath, before); err != nil {
			return err
		}
	} else if p, ok := strings.CutSuffix(full, "/restore"); ok {
		p, err := wikiPath(p)
		if err != nil {
			return err
		}
		var in struct {
			Revision string `json:"revision"`
		}
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		if page, err = a.wiki.Restore(r.Context(), currentUser(r), p, in.Revision); err != nil {
			return err
		}
	} else {
		return httpx.NotFound("not found")
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (a *API) deleteWikiPage(w http.ResponseWriter, r *http.Request) error {
	p, err := wikiPath(r.PathValue("path"))
	if err != nil {
		return err
	}
	if err := a.wiki.Delete(r.Context(), currentUser(r), p); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (a *API) searchWiki(w http.ResponseWriter, r *http.Request) error {
	limit, err := httpx.QueryInt(r, "limit", 20, 1, 100)
	if err != nil {
		return err
	}
	list, err := a.wiki.Search(r.Context(), r.URL.Query().Get("q"), limit)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) exportWiki(w http.ResponseWriter, r *http.Request) error {
	below, err := httpx.QueryBool(r, "subtree", false)
	if err != nil {
		return err
	}
	p := r.URL.Query().Get("path")
	if p != "" {
		if p, err = wikiPath(p); err != nil {
			return err
		}
	} else if !below {
		return httpx.BadRequest("path is required (or subtree=true for the whole wiki)")
	}
	list, err := a.wiki.Export(r.Context(), p, below)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) wikiMirror(w http.ResponseWriter, r *http.Request) error {
	httpx.WriteJSON(w, http.StatusOK, a.wiki.Mirror())
	return nil
}

func (a *API) uploadWikiMedia(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, a.cfg.MaxUploadBytes()+uploadOverhead)
	form, err := r.MultipartReader()
	if err != nil {
		return httpx.BadRequest("the body must be multipart/form-data")
	}
	var filename string
	var content []byte
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return a.uploadError(err)
		}
		if part.FormName() != "file" {
			continue
		}
		if filename != "" {
			return httpx.BadRequest("only one file per request")
		}
		filename = cleanFilename(rawFilename(part))
		if content, err = io.ReadAll(io.LimitReader(part, a.cfg.MaxUploadBytes()+1)); err != nil {
			return a.uploadError(err)
		}
		if int64(len(content)) > a.cfg.MaxUploadBytes() {
			return a.uploadTooLarge()
		}
	}
	switch {
	case filename == "":
		return httpx.Invalid("file", "is required")
	case len(content) == 0:
		return httpx.Invalid("file", "is empty")
	}
	contentType := detectContentType(content[:min(len(content), 512)])
	name, err := a.wiki.AddMedia(r.Context(), currentUser(r), filename, mediaExtension(filename, contentType), content)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"url": wiki.MediaURL(name), "filename": filename, "content_type": contentType,
		"size": len(content), "is_image": store.IsInlineImage(contentType),
	})
	return nil
}

var imageExtensions = map[string]string{
	"image/png": "png", "image/jpeg": "jpg", "image/gif": "gif", "image/webp": "webp", "image/avif": "avif", "image/bmp": "bmp",
}

var plainExtension = regexp.MustCompile(`^[a-z0-9]{1,10}$`)

// mediaExtension is the extension a file gets in the repository, where git web interfaces and
// people go by it: an image has that of its real format, and nothing else has that of an image.
func mediaExtension(filename, contentType string) string {
	if ext := imageExtensions[contentType]; ext != "" {
		return ext
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	if !plainExtension.MatchString(ext) || ext == "jpeg" || ext == "md" {
		return "bin"
	}
	for _, image := range imageExtensions {
		if ext == image {
			return "bin"
		}
	}
	return ext
}

func (a *API) serveWikiMedia(w http.ResponseWriter, r *http.Request) error {
	name := r.PathValue("name")
	content, id, err := a.wiki.Media(r.Context(), name)
	if err != nil {
		return err
	}
	contentType := detectContentType(content[:min(len(content), 512)])
	disposition := "attachment"
	if store.IsInlineImage(contentType) {
		disposition = "inline"
	}
	// The same precautions as for attachments (serveAttachment).
	h := w.Header()
	h.Set("Content-Type", servedType(contentType))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", contentDisposition(disposition, name))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", `"`+id+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
	return nil
}

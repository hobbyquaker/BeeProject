package api

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/avatar"
	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Profile pictures (docs/api.md, Session and users; D-25): everyone uploads their own, every
// signed-in user sees them.
//
// The upload is only ever input to internal/avatar: what is stored and served is a JPEG this
// server encoded, so nothing of the original file but its pixels reaches anybody.
func (a *API) registerAvatarRoutes(mux *http.ServeMux) {
	a.route(mux, "PUT /me/avatar", a.uploadAvatar)
	a.route(mux, "DELETE /me/avatar", a.deleteAvatar)
	a.route(mux, "GET "+strings.TrimPrefix(store.AvatarURLPrefix, Prefix)+"{key}", a.serveAvatar)
}

var avatarKeyPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (a *API) avatarLimit() int64 { return min(avatar.MaxBytes, a.cfg.MaxUploadBytes()) }

func (a *API) uploadAvatar(w http.ResponseWriter, r *http.Request) error {
	limit := a.avatarLimit()
	tooLarge := httpx.TooLarge("the picture is larger than %d MB", limit>>20)
	r.Body = http.MaxBytesReader(w, r.Body, limit+uploadOverhead)
	form, err := r.MultipartReader()
	if err != nil {
		return httpx.BadRequest("the body must be multipart/form-data")
	}
	var data []byte
	for found := false; ; {
		part, err := form.NextPart()
		if err == io.EOF {
			break
		}
		if err == nil && part.FormName() != "file" {
			continue
		}
		if err == nil && found {
			return httpx.BadRequest("only one file per request")
		}
		if err == nil {
			found = true
			data, err = io.ReadAll(io.LimitReader(part, limit+1))
		}
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) || int64(len(data)) > limit {
			return tooLarge
		}
		if err != nil {
			return httpx.BadRequest("cannot read the upload")
		}
	}
	if len(data) == 0 {
		return httpx.Invalid("file", "is required")
	}

	picture, err := avatar.Process(data)
	switch {
	case errors.Is(err, avatar.ErrUnsupported), errors.Is(err, avatar.ErrBroken), errors.Is(err, avatar.ErrTooLarge):
		return httpx.Invalid("file", err.Error())
	case err != nil:
		return err
	}
	user, err := a.store.SetAvatar(r.Context(), currentUser(r).ID, picture)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, user)
	return nil
}

func (a *API) deleteAvatar(w http.ResponseWriter, r *http.Request) error {
	user, err := a.store.RemoveAvatar(r.Context(), currentUser(r).ID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, user)
	return nil
}

func (a *API) serveAvatar(w http.ResponseWriter, r *http.Request) error {
	key := r.PathValue("key")
	if !avatarKeyPattern.MatchString(key) {
		return httpx.NotFound("no such picture")
	}
	pic, err := a.store.AvatarByKey(r.Context(), a.store.DB(), key)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", avatar.ContentType)
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	// A key never gets another picture, so the browser need not ask again. Not for shared
	// caches: only signed-in users may see it.
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	h.Set("ETag", `"`+pic.Key+`"`)
	http.ServeContent(w, r, "", pic.CreatedAt.Time, bytes.NewReader(pic.Image))
	return nil
}

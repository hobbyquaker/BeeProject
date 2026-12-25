package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

const (
	// uploadOverhead is what a multipart request may be larger than its file.
	uploadOverhead = 64 << 10
	// inlineGrace is how long an inline image may be without a text that references it.
	inlineGrace = 24 * time.Hour
	// orphanGrace is how old a file without a row must be before it is swept. The row follows
	// right after the file's last write, so this leaves ample room for uploads in flight.
	orphanGrace = 24 * time.Hour
	// maxFilenameLength is in characters.
	maxFilenameLength = 200
)

// Attachments (docs/api.md, Attachments).
//
// Uploads are hostile until proven otherwise: the file is stored under a random name, the
// client's filename is only ever text, its content type is ignored, and only images of known
// raster formats, recognized by their content, are served to be shown in place.
func (a *API) registerAttachmentRoutes(mux *http.ServeMux) {
	a.route(mux, "POST /projects/{id}/attachments", a.uploadAttachment)
	a.route(mux, "GET /attachments/{id}/raw", a.serveAttachment)
	a.route(mux, "DELETE /attachments/{id}", a.deleteAttachment)
	a.addJob("unused uploads", time.Hour, a.cleanUploads)
}

func (a *API) uploadAttachment(w http.ResponseWriter, r *http.Request) error {
	projectID, _, err := a.pathProject(r, store.RoleMember)
	if err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, a.cfg.MaxUploadBytes()+uploadOverhead)
	form, err := r.MultipartReader()
	if err != nil {
		return httpx.BadRequest("the body must be multipart/form-data")
	}

	att := store.Attachment{ProjectID: projectID, Uploader: *currentUser(r)}
	keep := false
	defer func() {
		if att.StoredName != "" && !keep {
			a.removeUpload(att.StoredName)
		}
	}()
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return a.uploadError(err)
		}
		switch part.FormName() {
		case "task_id":
			raw, err := io.ReadAll(io.LimitReader(part, 32))
			if err != nil {
				return a.uploadError(err)
			}
			if len(raw) == 0 {
				continue // an empty form field: no task
			}
			id, err := strconv.ParseInt(string(raw), 10, 64)
			if err != nil || id < 1 {
				return httpx.Invalid("task_id", "must be an id")
			}
			att.TaskID = &id
		case "file":
			if att.StoredName != "" {
				return httpx.BadRequest("only one file per request")
			}
			att.Filename = cleanFilename(rawFilename(part))
			att.StoredName = newStoredName()
			if att.Size, att.ContentType, err = a.saveUpload(att.StoredName, part); err != nil {
				return err
			}
		}
	}
	switch {
	case att.StoredName == "":
		return httpx.Invalid("file", "is required")
	case att.Size == 0:
		return httpx.Invalid("file", "is empty")
	case att.TaskID == nil && !store.IsInlineImage(att.ContentType):
		return httpx.Invalid("file", "must be an image when no task is given")
	}

	created, err := a.store.CreateAttachment(r.Context(), att)
	if errors.Is(err, store.ErrTaskNotInProject) {
		return httpx.Invalid("task_id", "is not a task of this project")
	}
	if err != nil {
		return err
	}
	keep = true
	httpx.WriteJSON(w, http.StatusCreated, created)
	return nil
}

// saveUpload writes the content to a new file in the upload directory and detects its type.
func (a *API) saveUpload(storedName string, content io.Reader) (size int64, contentType string, err error) {
	if err := os.MkdirAll(a.cfg.UploadDir(), 0o750); err != nil {
		return 0, "", err
	}
	f, err := os.OpenFile(a.uploadPath(storedName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()

	head := make([]byte, 512)
	n, err := io.ReadFull(content, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return 0, "", a.uploadError(err)
	}
	head = head[:n]
	if _, err := f.Write(head); err != nil {
		return 0, "", err
	}
	limit := a.cfg.MaxUploadBytes()
	dst := &fileWriter{f: f}
	rest, err := io.Copy(dst, io.LimitReader(content, limit-int64(n)+1))
	if dst.err != nil {
		return 0, "", dst.err // our disk, not the client
	}
	if err != nil {
		return 0, "", a.uploadError(err)
	}
	if size = int64(n) + rest; size > limit {
		return 0, "", a.uploadTooLarge()
	}
	if err := f.Sync(); err != nil {
		return 0, "", err
	}
	return size, detectContentType(head), f.Close()
}

// fileWriter remembers a write error, to tell it from a read error after io.Copy.
type fileWriter struct {
	f   *os.File
	err error
}

func (w *fileWriter) Write(p []byte) (int, error) {
	n, err := w.f.Write(p)
	if err != nil {
		w.err = err
	}
	return n, err
}

// uploadError explains a failure to read the request.
func (a *API) uploadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return a.uploadTooLarge()
	}
	return httpx.BadRequest("cannot read the upload")
}

func (a *API) uploadTooLarge() error {
	return httpx.TooLarge("the file is larger than %d MB", a.cfg.MaxUploadMB)
}

func (a *API) serveAttachment(w http.ResponseWriter, r *http.Request) error {
	att, err := a.pathAttachment(r, store.RoleViewer)
	if err != nil {
		return err
	}
	f, err := os.Open(a.uploadPath(att.StoredName))
	if errors.Is(err, fs.ErrNotExist) {
		a.log.Error("the file of an attachment is missing", "attachment", att.ID, "file", att.StoredName)
		return httpx.NotFound("the file is missing")
	}
	if err != nil {
		return err
	}
	defer f.Close()
	serveUpload(w, r, f, att.ContentType, att.Filename, att.StoredName, att.CreatedAt.Time)
	return nil
}

// serveUpload sends an uploaded file: pictures to be shown in place, everything else as a download.
func serveUpload(w http.ResponseWriter, r *http.Request, f *os.File, contentType, filename, storedName string, created time.Time) {
	disposition := "attachment"
	if store.IsInlineImage(contentType) {
		disposition = "inline"
	}
	h := w.Header()
	h.Set("Content-Type", servedType(contentType))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", contentDisposition(disposition, filename))
	// Whatever a browser makes of the file, it runs no script and has no access to the origin.
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	// The content of an id never changes, but every use asks again whether the user may see it.
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", `"`+storedName+`"`)
	http.ServeContent(w, r, "", created, f)
}

func (a *API) deleteAttachment(w http.ResponseWriter, r *http.Request) error {
	att, err := a.pathAttachment(r, store.RoleMember)
	if err != nil {
		return err
	}
	if att, err = a.store.DeleteAttachment(r.Context(), att.ID, currentUser(r).ID); err != nil {
		return err
	}
	a.removeUpload(att.StoredName)
	httpx.NoContent(w)
	return nil
}

func (a *API) pathAttachment(r *http.Request, min store.Role) (*store.Attachment, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	att, err := a.store.Attachment(r.Context(), a.store.DB(), id)
	if err != nil {
		return nil, err
	}
	_, err = a.requireResourceRole(r, att.ProjectID, min)
	return att, err
}

// requireResourceRole is requireProjectRole for something addressed by its own id: to a
// non-member it answers exactly as if the thing did not exist.
func (a *API) requireResourceRole(r *http.Request, projectID int64, min store.Role) (store.Role, error) {
	role, err := a.store.ProjectRole(r.Context(), a.store.DB(), projectID, currentUser(r).ID)
	if err != nil {
		return "", err
	}
	return role, checkRole(role, min)
}

// cleanUploads is the periodic job: it removes inline images that no text references, files that
// were attached to a message to the assistant and never sent, and
// files that no row names (left behind when a task or a project is deleted, or by a crash).
func (a *API) cleanUploads(ctx context.Context) error {
	now := time.Now()
	unused, err := a.store.DeleteUnreferencedInline(ctx, store.TimeOf(now.Add(-inlineGrace)))
	if err != nil {
		return err
	}
	// attached to a message to the assistant that was never sent
	unsent, err := a.store.DeleteUnsentAssistantAttachments(ctx, store.TimeOf(now.Add(-inlineGrace)))
	if err != nil {
		return err
	}
	unused = append(unused, unsent...)
	for _, name := range unused {
		a.removeUpload(name)
	}

	entries, err := os.ReadDir(a.cfg.UploadDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	known, err := a.store.StoredNames(ctx, a.store.DB())
	if err != nil {
		return err
	}
	orphans := 0
	for _, e := range entries {
		// Only files this code wrote; whatever else someone put there is theirs.
		if !e.Type().IsRegular() || !storedNamePattern.MatchString(e.Name()) || known[e.Name()] {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < orphanGrace {
			continue
		}
		a.removeUpload(e.Name())
		orphans++
	}
	if len(unused) > 0 || orphans > 0 {
		a.log.Info("removed unused uploads", "files", len(unused), "orphaned_files", orphans)
	}
	return nil
}

func (a *API) uploadPath(storedName string) string {
	return filepath.Join(a.cfg.UploadDir(), storedName)
}

// removeUpload deletes a file. A failure is only logged: the cleanup job tries again.
func (a *API) removeUpload(storedName string) {
	if err := os.Remove(a.uploadPath(storedName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		a.log.Error("cannot remove an uploaded file", "file", storedName, "err", err)
	}
}

var storedNamePattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// newStoredName is 128 random bits: nothing of the client's filename reaches the disk.
func newStoredName() string {
	b := make([]byte, 16)
	rand.Read(b) //nolint:errcheck // never fails, see crypto/rand
	return hex.EncodeToString(b)
}

// detectContentType looks at the content only. net/http knows the usual formats; AVIF is added.
func detectContentType(head []byte) string {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" && (string(head[8:12]) == "avif" || string(head[8:12]) == "avis") {
		return "image/avif"
	}
	return http.DetectContentType(head)
}

// servedType is the Content-Type for a download. Types a browser could execute (HTML, XML and
// with it SVG) and everything unknown go out as plain bytes.
func servedType(contentType string) string {
	base, _, _ := strings.Cut(contentType, ";")
	switch {
	case store.IsInlineImage(base), base == "text/plain", base == "application/pdf", base == "application/zip",
		base == "application/x-gzip", strings.HasPrefix(base, "audio/"), strings.HasPrefix(base, "video/"):
		return contentType
	}
	return "application/octet-stream"
}

// rawFilename returns the filename the client sent. Part.FileName would already cut it at
// slashes, but not at backslashes; cleanFilename treats both alike.
func rawFilename(part *multipart.Part) string {
	_, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
	if err != nil {
		return ""
	}
	return params["filename"]
}

// cleanFilename makes the client's filename fit to be shown and offered for saving: the last
// path element, valid UTF-8, no control or invisible formatting characters (which can disguise
// an extension), and of limited length with the extension kept.
func cleanFilename(name string) string {
	name = strings.ToValidUTF8(name, "_")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if strings.Trim(name, ". ") == "" {
		return "file"
	}
	if utf8.RuneCountInString(name) > maxFilenameLength {
		ext := []rune(filepath.Ext(name))
		if len(ext) > 20 {
			ext = nil
		}
		name = string([]rune(name)[:maxFilenameLength-len(ext)]) + string(ext)
	}
	return name
}

// contentDisposition builds the header; mime quotes the name, or encodes it per RFC 2231 when
// it is not ASCII.
func contentDisposition(disposition, filename string) string {
	if v := mime.FormatMediaType(disposition, map[string]string{"filename": filename}); v != "" {
		return v
	}
	return disposition
}

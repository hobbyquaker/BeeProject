package api

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Files attached to messages to the assistant (docs/api.md, Assistant; roadmap item 97). They are
// uploads like those of tasks (attachments.go: the same directory, names, limit and headers) but
// belong to one user, and beside the file as it came lies what the model gets of it.

func (a *API) uploadAssistantAttachment(w http.ResponseWriter, r *http.Request) error {
	if len(a.assistantTakes()) == 0 {
		return &httpx.Error{Status: http.StatusConflict, Code: assistant.CodeOff, Message: "the assistant takes no files with the model that is set up"}
	}
	r.Body = http.MaxBytesReader(w, r.Body, a.cfg.MaxUploadBytes()+uploadOverhead)
	form, err := r.MultipartReader()
	if err != nil {
		return httpx.BadRequest("the body must be multipart/form-data")
	}
	part, err := form.NextPart()
	if err != nil {
		return a.uploadError(err)
	}
	if part.FormName() != "file" {
		return httpx.Invalid("file", "is required, and nothing else")
	}

	att := &store.AssistantAttachment{ID: assistant.NewFileID(), UserID: currentUser(r).ID, Filename: cleanFilename(rawFilename(part)), StoredName: newStoredName()}
	keep := false
	defer func() {
		if !keep {
			a.removeUpload(att.StoredName)
			if att.ModelName != "" {
				a.removeUpload(att.ModelName)
			}
		}
	}()
	if att.Size, _, err = a.saveUpload(att.StoredName, part); err != nil {
		return err
	}
	data, err := os.ReadFile(a.uploadPath(att.StoredName))
	if err != nil {
		return err
	}
	p, err := assistant.Prepare(data)
	if err != nil {
		return conversationError(err)
	}
	att.Kind, att.ContentType, att.Width, att.Height, att.Pages = p.Kind, p.ContentType, p.Width, p.Height, p.Pages
	att.ModelName, att.ModelSize = att.StoredName, att.Size
	if p.Data != nil {
		att.ModelName = newStoredName()
		if att.ModelSize, _, err = a.saveUpload(att.ModelName, bytes.NewReader(p.Data)); err != nil {
			return err
		}
	}
	if att.ModelSize > assistant.MaxAttached {
		return &httpx.Error{Status: http.StatusRequestEntityTooLarge, Code: httpx.CodeTooLarge, Message: fmt.Sprintf("the assistant takes files of at most %d MB", assistant.MaxAttached>>20)}
	}
	if err := a.store.CreateAssistantAttachment(r.Context(), att); err != nil {
		return err
	}
	keep = true
	httpx.WriteJSON(w, http.StatusCreated, assistant.ViewFile(*att))
	return nil
}

// assistantTakes are the kinds of files the default provider takes.
func (a *API) assistantTakes() []string {
	_, cfg, ok := a.assistantInstance().Provider("")
	if !ok {
		return nil
	}
	return assistant.FilesTaken(cfg)
}

// serveAssistantAttachment sends a file to the person who attached it, and to nobody else: as it was
// uploaded (raw), or the picture the model gets, upright and small enough for a page (view).
func (a *API) serveAssistantAttachment(w http.ResponseWriter, r *http.Request) error {
	att, err := a.store.AssistantAttachment(r.Context(), a.store.DB(), currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	name, contentType, filename := att.StoredName, att.ContentType, att.Filename
	switch form := r.PathValue("form"); {
	case form == "raw":
	case form == "view" && att.Kind == store.AssistantImage:
		name, contentType = att.ModelName, "image/jpeg"
		filename = strings.TrimSuffix(filename, filepath.Ext(filename)) + ".jpg"
	default:
		return httpx.NotFound("not found")
	}
	f, err := os.Open(a.uploadPath(name))
	if errors.Is(err, fs.ErrNotExist) {
		a.log.Error("the file of an attachment is missing", "assistant_attachment", att.ID, "file", name)
		return httpx.NotFound("the file is missing")
	}
	if err != nil {
		return err
	}
	defer f.Close()
	serveUpload(w, r, f, contentType, filename, name, att.CreatedAt.Time)
	return nil
}

func (a *API) deleteAssistantAttachment(w http.ResponseWriter, r *http.Request) error {
	files, err := a.store.DeleteAssistantAttachment(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, store.ErrAssistantAttachmentSent) {
		return &httpx.Error{Status: http.StatusConflict, Code: assistant.CodeState, Message: "it belongs to a message: it goes with the conversation"}
	}
	if err != nil {
		return err
	}
	assistantFiles{a}.Remove(files)
	httpx.NoContent(w)
	return nil
}

// assistantFiles is the upload directory as the assistant sees it.
type assistantFiles struct{ a *API }

func (f assistantFiles) Read(name string) ([]byte, error) { return os.ReadFile(f.a.uploadPath(name)) }

func (f assistantFiles) Remove(names []string) {
	for _, name := range names {
		f.a.removeUpload(name)
	}
}

// attachment is "put a file of the conversation on a task": the upload of the task page, with the
// file as the person gave it.
func (c *opCheck) attachment(args opArgs) (*assistant.Item, *plannedOp, error) {
	t, err := c.onTask(args)
	if err != nil {
		return nil, nil, err
	}
	f, err := assistant.FindAttachment(c.in.Files, args.str("file"))
	if err != nil {
		return nil, nil, err
	}
	name := f.Filename
	if n := args.str("name"); n != "" {
		name = cleanFilename(withEnding(n, filepath.Ext(f.Filename)))
	}
	item := &assistant.Item{Op: "add_attachment", Project: t.project.Key, Target: t.target(), Title: name}
	if name != f.Filename {
		item.Fields = append(item.Fields, assistant.FieldChange{Field: "file", To: f.Filename})
	}
	return item, &plannedOp{Op: item.Op, Method: http.MethodPost, Path: fmt.Sprintf("/projects/%d/attachments", t.project.ID),
		Body: map[string]any{"attachment": f.ID, "filename": name}, Task: t.idText()}, nil
}

var fileEnding = regexp.MustCompile(`^\.[A-Za-z][A-Za-z0-9]{1,4}$`)

// withEnding gives a file name the ending of the file it is for: it says what the file is.
func withEnding(name, ending string) string {
	switch have := filepath.Ext(name); {
	case strings.EqualFold(have, ending):
		return name
	case fileEnding.MatchString(have):
		return strings.TrimSuffix(name, have) + ending
	}
	return strings.TrimRight(name, ". ") + ending // "Angebot Nr. 12" has none
}

// uploadBody is a multipart body for inProcess.
type uploadBody struct {
	data        []byte
	contentType string
}

func (r *opRun) applyAttachment(op *plannedOp, path string) error {
	id, _ := op.Body["attachment"].(string)
	name, _ := op.Body["filename"].(string)
	body, err := r.x.a.attachmentUpload(r.ctx, r.userID, id, name, r.taskID(op))
	if err != nil {
		return err
	}
	var made struct {
		ID int64 `json:"id"`
	}
	if err := r.do(op.Method, path, body, &made); err != nil {
		return err
	}
	op.Done, op.ID, op.TaskID = true, made.ID, r.taskID(op)
	return nil
}

// attachmentUpload is the request that puts a user's file on a task.
func (a *API) attachmentUpload(ctx context.Context, userID int64, id, name string, taskID int64) (*uploadBody, error) {
	att, err := a.store.AssistantAttachment(ctx, a.store.DB(), userID, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, errors.New("the attached file is not there any more")
	}
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(a.uploadPath(att.StoredName))
	if err != nil {
		return nil, errors.New("the attached file cannot be read any more")
	}
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	if err := form.WriteField("task_id", fmt.Sprint(taskID)); err != nil {
		return nil, err
	}
	part, err := form.CreateFormFile("file", cmp.Or(name, att.Filename))
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(data); err != nil {
		return nil, err
	}
	if err := form.Close(); err != nil {
		return nil, err
	}
	return &uploadBody{b.Bytes(), form.FormDataContentType()}, nil
}

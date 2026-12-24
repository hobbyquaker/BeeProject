package api

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR rest of the picture")

type attachmentJSON struct {
	ID          int64
	TaskID      *int64 `json:"task_id"`
	Filename    string
	ContentType string `json:"content_type"`
	Size        int64
	URL         string
	IsImage     bool `json:"is_image"`
	Uploader    store.User
}

// files lists what is in the upload directory.
func (e *testEnv) files(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(e.cfg.UploadDir())
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func (tm *team) attachPath() string { return fmt.Sprintf("/projects/%d/attachments", tm.p.ID) }

func TestAttachments(t *testing.T) {
	tm := newTeam(t)
	task := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID})
	fields := map[string]string{"task_id": fmt.Sprint(task)}

	tap := tm.viewer.listen()
	var a attachmentJSON
	tm.member.upload(tm.attachPath(), fields, "a.png", pngBytes).ok(t, 201, &a)
	if a.TaskID == nil || *a.TaskID != task || a.Filename != "a.png" || a.ContentType != "image/png" || !a.IsImage ||
		a.Size != int64(len(pngBytes)) || a.URL != fmt.Sprintf("/api/v1/attachments/%d/raw", a.ID) || a.Uploader.ID != tm.member.ID {
		t.Errorf("attachment: %+v", a)
	}
	tap.expect(t, "task.detail_changed")
	if data := tap.expect(t, "task.updated"); data["task"].(map[string]any)["attachment_count"] != 1.0 {
		t.Errorf("updated: %v", data)
	}
	if files := tm.files(t); len(files) != 1 || !storedNamePattern.MatchString(files[0]) {
		t.Errorf("files: %v", files)
	}

	resp := tm.viewer.get(a.URL).ok(t, 200, nil)
	if !bytes.Equal(resp.Body.Bytes(), pngBytes) {
		t.Error("the content differs")
	}
	h := resp.Header()
	for k, want := range map[string]string{
		"Content-Type": "image/png", "Content-Disposition": "inline; filename=a.png", "X-Content-Type-Options": "nosniff",
		"Content-Security-Policy": "default-src 'none'; sandbox", "Cache-Control": "private, no-cache",
	} {
		if h.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, h.Get(k), want)
		}
	}
	tm.viewer.request("GET", a.URL, nil, map[string]string{"If-None-Match": h.Get("ETag")}).ok(t, 304, nil)
	if part := tm.viewer.request("GET", a.URL, nil, map[string]string{"Range": "bytes=1-3"}).ok(t, 206, nil).Body.String(); part != "PNG" {
		t.Errorf("range: %q", part)
	}

	tm.owner.delete(fmt.Sprintf("/attachments/%d", a.ID)).ok(t, 204, nil)
	tap.expect(t, "task.detail_changed")
	tap.expect(t, "task.updated")
	if files := tm.files(t); len(files) != 0 {
		t.Errorf("left behind: %v", files)
	}
	tm.owner.get(a.URL).fail(t, 404, "not_found")
	for kind, data := range map[string]string{"attachment_added": `{"from":null,"to":"a.png"}`, "attachment_removed": `{"from":"a.png","to":null}`} {
		if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM activity WHERE task_id = ? AND kind = ? AND data = ?`, task, kind, data); n != 1 {
			t.Errorf("%s: %d rows", kind, n)
		}
	}

	// The id of a deleted attachment is not given to another file: texts may still name it.
	var next attachmentJSON
	tm.member.upload(tm.attachPath(), nil, "b.png", pngBytes).ok(t, 201, &next)
	if next.ID <= a.ID || next.TaskID != nil {
		t.Errorf("next: %+v", next)
	}
	tap.none(t) // an inline image belongs to no task

	// The row is there but the file is not.
	os.Remove(filepath.Join(tm.cfg.UploadDir(), tm.files(t)[0]))
	tm.member.get(next.URL).fail(t, 404, "not_found")
	tm.member.delete(fmt.Sprintf("/attachments/%d", next.ID)).ok(t, 204, nil)
}

func TestAttachmentPermissions(t *testing.T) {
	tm := newTeam(t)
	task := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID})
	fields := map[string]string{"task_id": fmt.Sprint(task)}
	for _, m := range []struct {
		who                  *testClient
		upload, read, delete int
	}{{tm.owner, 201, 200, 204}, {tm.member, 201, 200, 204}, {tm.viewer, 403, 200, 403}, {tm.stranger, 404, 404, 404}, {tm.anonymous(), 401, 401, 401}} {
		for _, f := range []map[string]string{fields, nil} {
			var a attachmentJSON
			tm.owner.upload(tm.attachPath(), f, "a.png", pngBytes).ok(t, 201, &a)
			m.who.upload(tm.attachPath(), f, "a.png", pngBytes).ok(t, m.upload, nil)
			m.who.get(a.URL).ok(t, m.read, nil)
			m.who.delete(fmt.Sprintf("/attachments/%d", a.ID)).ok(t, m.delete, nil)
		}
	}
	var a attachmentJSON
	tm.owner.upload(tm.attachPath(), nil, "a.png", pngBytes).ok(t, 201, &a)
	if x, y := tm.stranger.get(a.URL).Body.String(), tm.stranger.get("/attachments/9999/raw").Body.String(); x != y {
		t.Errorf("a stranger can tell: %s %s", x, y)
	}

	// The task must be in the project of the URL, whatever else the caller can see.
	foreign := dbtest.Project(t, tm.db, "FOR", tm.stranger.ID)
	hidden := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: foreign.ID})
	before := len(tm.files(t))
	for _, id := range []string{fmt.Sprint(hidden), "9999", "0", "x", "1 OR 1=1"} {
		e := tm.member.upload(tm.attachPath(), map[string]string{"task_id": id}, "a.png", pngBytes).fail(t, 422, "validation")
		if e.Fields["task_id"] == "" {
			t.Errorf("%s: %v", id, e.Fields)
		}
	}
	if len(tm.files(t)) != before {
		t.Error("a refused upload left its file")
	}
}

func TestHostileContent(t *testing.T) {
	tm := newTeam(t)
	task := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID})
	fields := map[string]string{"task_id": fmt.Sprint(task)}
	const script = "<script>alert(1)</script>"
	tests := []struct {
		name, filename, content string
		served                  string // the Content-Type
		inline                  bool
	}{
		{"html as png", "cute.png", "<!DOCTYPE html><html>" + script, "application/octet-stream", false},
		{"html after space", "cute.png", "\n\n  " + script, "application/octet-stream", false},
		{"html after text", "cute.png", "hello " + script, "text/plain; charset=utf-8", false},
		{"svg", "logo.svg", `<svg xmlns="http://www.w3.org/2000/svg">` + script + `</svg>`, "text/plain; charset=utf-8", false},
		{"svg with xml head", "logo.svg", `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`, "application/octet-stream", false},
		{"svg as png", "logo.png", `<svg xmlns="http://www.w3.org/2000/svg">` + script + `</svg>`, "text/plain; charset=utf-8", false},
		{"pdf", "bill.pdf", "%PDF-1.7 …", "application/pdf", false},
		{"unknown", "x.bin", "\x00\x01\x02\x03", "application/octet-stream", false},
		{"image with html behind it", "x.html", "GIF89a" + script, "image/gif", true},
		{"jpeg", "x.jpg", "\xff\xd8\xff\xe0 …", "image/jpeg", true},
		{"webp", "x.webp", "RIFF\x00\x00\x00\x00WEBPVP8 ", "image/webp", true},
		{"avif", "x.avif", "\x00\x00\x00\x20ftypavif\x00\x00\x00\x00avifmif1", "image/avif", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var a attachmentJSON
			tm.member.upload(tm.attachPath(), fields, tt.filename, []byte(tt.content)).ok(t, 201, &a)
			h := tm.member.get(a.URL).ok(t, 200, nil).Header()
			disposition, _, err := mime.ParseMediaType(h.Get("Content-Disposition"))
			if err != nil || (disposition == "inline") != tt.inline || a.IsImage != tt.inline {
				t.Errorf("disposition %q, is_image %v", h.Get("Content-Disposition"), a.IsImage)
			}
			if h.Get("Content-Type") != tt.served || h.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("Content-Type %q, nosniff %q", h.Get("Content-Type"), h.Get("X-Content-Type-Options"))
			}
			// Without a task only images are taken.
			resp := tm.member.upload(tm.attachPath(), nil, tt.filename, []byte(tt.content))
			if tt.inline {
				resp.ok(t, 201, nil)
			} else {
				resp.fail(t, 422, "validation")
			}
		})
	}
}

// rawUpload sends a hand-written multipart body with the boundary "b".
func (c *testClient) rawUpload(path, body string) *testResponse {
	return c.request("POST", path, io.Reader(strings.NewReader(body)), map[string]string{"Content-Type": "multipart/form-data; boundary=b"})
}

func TestHostileFilenames(t *testing.T) {
	tm := newTeam(t)
	for header, want := range map[string]string{
		`filename="../../../etc/passwd"`:                  "passwd",
		`filename="/etc/cron.d/x"`:                        "x",
		`filename="..\\..\\windows\\evil.png"`:            "evil.png",
		`filename=".."`:                                   "file",
		`filename="a/.."`:                                 "file",
		`filename=""`:                                     "file",
		`filename="a/"`:                                   "file",
		`foo="bar"`:                                       "file",
		`filename="a\"; filename=b.html"`:                 `a"; filename=b.html`,
		`filename*=UTF-8''a%0d%0aX-Evil%3A%20.png`:        "aX-Evil: .png",
		`filename*=UTF-8''..%2f..%2fx%00.png`:             "x.png",
		"filename=\"Küche 🐝.png\"":                        "Küche 🐝.png",
		"filename=\"photo\u202egnp.exe\"":                 "photognp.exe",
		`filename="` + strings.Repeat("ä", 300) + `.png"`: strings.Repeat("ä", 196) + ".png",
	} {
		var a attachmentJSON
		tm.member.rawUpload(tm.attachPath(), "--b\r\nContent-Disposition: form-data; name=\"file\"; "+header+
			"\r\nContent-Type: text/html\r\n\r\n"+string(pngBytes)+"\r\n--b--\r\n").ok(t, 201, &a)
		if a.Filename != want || a.ContentType != "image/png" {
			t.Errorf("%s: %q (%s), want %q", header, a.Filename, a.ContentType, want)
		}
		raw := tm.member.get(a.URL).ok(t, 200, nil)
		disposition, params, err := mime.ParseMediaType(raw.Header().Get("Content-Disposition"))
		if err != nil || disposition != "inline" || params["filename"] != want {
			t.Errorf("%s: Content-Disposition %q", header, raw.Header().Get("Content-Disposition"))
		}
	}
	// Nothing was written outside the upload directory, and nothing in it by a client's name.
	for _, name := range tm.files(t) {
		if !storedNamePattern.MatchString(name) {
			t.Errorf("file %q", name)
		}
	}
	entries, _ := os.ReadDir(tm.cfg.DataDir)
	for _, e := range entries {
		if e.Name() != "uploads" && !strings.HasPrefix(e.Name(), "beeproject.db") {
			t.Errorf("unexpected %q in the data directory", e.Name())
		}
	}
}

func TestUploadLimitsAndBrokenRequests(t *testing.T) {
	tm := newTeam(t)
	limit := int(tm.cfg.MaxUploadBytes())
	image := func(size int) []byte { return append(bytes.Clone(pngBytes), make([]byte, size-len(pngBytes))...) }

	var a attachmentJSON
	tm.member.upload(tm.attachPath(), nil, "max.png", image(limit)).ok(t, 201, &a)
	if a.Size != int64(limit) {
		t.Errorf("size %d", a.Size)
	}
	tm.member.upload(tm.attachPath(), nil, "over.png", image(limit+1)).fail(t, 413, "too_large")
	tm.member.upload(tm.attachPath(), nil, "huge.png", image(3*limit)).fail(t, 413, "too_large")
	tm.member.upload(tm.attachPath(), map[string]string{"junk": strings.Repeat("x", 2*limit)}, "a.png", pngBytes).fail(t, 413, "too_large")

	if e := tm.member.upload(tm.attachPath(), nil, "empty.png", nil).fail(t, 422, "validation"); e.Fields["file"] == "" {
		t.Errorf("fields: %v", e.Fields)
	}
	part := "--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.png\"\r\n\r\n" + string(pngBytes) + "\r\n"
	tm.member.rawUpload(tm.attachPath(), "--b--\r\n").fail(t, 422, "validation")
	tm.member.rawUpload(tm.attachPath(), part+part+"--b--\r\n").fail(t, 400, "bad_request")
	tm.member.rawUpload(tm.attachPath(), part[:len(part)-10]).fail(t, 400, "bad_request") // cut off
	tm.member.post(tm.attachPath(), map[string]any{"file": "x"}).fail(t, 400, "bad_request")

	// The task may follow the file.
	task := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID})
	tm.member.rawUpload(tm.attachPath(), part+fmt.Sprintf("--b\r\nContent-Disposition: form-data; name=\"task_id\"\r\n\r\n%d\r\n--b--\r\n", task)).ok(t, 201, &a)
	if a.TaskID == nil || *a.TaskID != task {
		t.Errorf("task: %+v", a)
	}
	if files, rows := len(tm.files(t)), dbtest.Count(t, tm.db, `SELECT count(*) FROM attachments`); files != 2 || rows != 2 {
		t.Errorf("%d files, %d rows, want 2: refused uploads must leave nothing", files, rows)
	}
}

func TestCleanUploads(t *testing.T) {
	tm := newTeam(t)
	task := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID})
	upload := func(fields map[string]string) attachmentJSON {
		t.Helper()
		var a attachmentJSON
		tm.member.upload(tm.attachPath(), fields, "a.png", pngBytes).ok(t, 201, &a)
		return a
	}
	clean := func() {
		t.Helper()
		if err := tm.api.cleanUploads(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	clean() // no upload directory yet

	inDescription, inComment, unused, fresh := upload(nil), upload(nil), upload(nil), upload(nil)
	listed := upload(map[string]string{"task_id": fmt.Sprint(task)})
	doomed := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID})
	cascaded := upload(map[string]string{"task_id": fmt.Sprint(doomed)})
	dbtest.Exec(t, tm.db, `UPDATE tasks SET description = ? WHERE id = ?`, "![a](http://bee.test"+inDescription.URL+")", task)
	var c store.Comment
	tm.member.post(fmt.Sprintf("/tasks/%d/comments", task), map[string]any{"body": "![a](" + inComment.URL + ")"}).ok(t, 201, &c)

	clean()
	if n := len(tm.files(t)); n != 6 {
		t.Fatalf("%d files: a fresh upload was removed", n)
	}

	// Two days later, except for one.
	old := time.Now().Add(-48 * time.Hour)
	dbtest.Exec(t, tm.db, `UPDATE attachments SET created_at = ? WHERE id <> ?`, store.TimeOf(old), fresh.ID)
	age := func(name string) {
		if err := os.Chtimes(filepath.Join(tm.cfg.UploadDir(), name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range tm.files(t) {
		age(name)
	}
	dbtest.Exec(t, tm.db, `DELETE FROM tasks WHERE id = ?`, doomed)
	write := func(name string) {
		if err := os.WriteFile(filepath.Join(tm.cfg.UploadDir(), name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	inFlight := newStoredName() // a file without a row yet
	write(inFlight)
	write("README") // not ours
	age("README")

	clean()
	for _, a := range []attachmentJSON{inDescription, inComment, fresh, listed} {
		tm.member.get(a.URL).ok(t, 200, nil)
	}
	for _, a := range []attachmentJSON{unused, cascaded} {
		tm.member.get(a.URL).fail(t, 404, "not_found")
	}
	files := strings.Join(tm.files(t), " ")
	if len(tm.files(t)) != 6 || !strings.Contains(files, inFlight) || !strings.Contains(files, "README") {
		t.Errorf("files: %s", files)
	}

	// Once the comment is gone, its image goes too.
	tm.member.delete(fmt.Sprintf("/comments/%d", c.ID)).ok(t, 204, nil)
	clean()
	tm.member.get(inComment.URL).fail(t, 404, "not_found")
}

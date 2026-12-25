package api

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/avatar/avatartest"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// Item 97: files attached to messages to the assistant. The fake refuses a file that is not what
// it says it is, and a thinking block whose conversation differs by a byte: so an answer to a later
// question also proves that a picture is sent the same way every time.

var testPDF = []byte("%PDF-1.4\n1 0 obj <</Type/Page>> endobj 2 0 obj <</Type/Page>> endobj\ntrailer <<>>\n%%EOF")

// wallPhoto is a w×h photo as a phone stores it: on its side, with the place in it.
func wallPhoto(w, h int) []byte {
	return avatartest.PhoneJPEG(avatartest.Stored(avatartest.Quadrants(w, h), 6), 6)
}

// attach uploads a file for a message.
func (c *testClient) attach(t *testing.T, name string, data []byte) assistant.FileView {
	t.Helper()
	var f assistant.FileView
	c.upload("/assistant/attachments", nil, name, data).ok(t, 201, &f)
	return f
}

func errorCode(evs []assistant.Event) string {
	for _, e := range evs {
		if e.Type == "error" {
			return e.Code
		}
	}
	return ""
}

func TestAssistantAttachments(t *testing.T) {
	for _, kind := range []string{llm.KindAnthropic, llm.KindOpenAI} {
		t.Run(kind, func(t *testing.T) {
			r := newAssistantRig(t)
			r.inst.set(func(i *testInstance) { i.kind = kind })
			h := newHousehold(t, r)
			conv := h.olga.conversation(t)
			photo := wallPhoto(2100, 2800)
			r.cfg.MaxUploadMB = 25
			img := h.olga.attach(t, "IMG_0001.jpg", photo)
			doc := h.olga.attach(t, `C:\Angebote\Angebot.pdf`, testPDF)
			list := h.olga.attach(t, "liste.csv", []byte("Gr\xf6\xdfe;12"))
			if img.Kind != "image" || img.Size != int64(len(photo)) || img.Height <= img.Width || img.ViewURL == "" || img.Name != "" ||
				doc.Kind != "pdf" || doc.Pages != 2 || doc.Filename != "Angebot.pdf" || doc.ViewURL != "" || list.Kind != "text" {
				t.Fatalf("%+v %+v %+v", img, doc, list)
			}

			// a message of files only
			r.script(thinks("", "Gesehen."))
			evs := h.olga.ask(t, conv, "", nil, img.ID, doc.ID, list.ID)
			noError(t, "files only", evs)
			if u := evs[0]; u.Type != "user" || len(u.Attachments) != 3 || u.Attachments[1].Name != "att2" || u.Attachments[1].Filename != "Angebot.pdf" {
				t.Fatalf("the user event: %+v", u)
			}
			var v assistant.View
			h.olga.get("/assistant/conversations/"+conv).ok(t, 200, &v)
			if v.Title != "IMG_0001.jpg, Angebot.pdf, liste.csv" {
				t.Errorf("title %q", v.Title)
			}
			sent := r.last()
			for _, want := range []string{"Größe;12", `attached to this message: att1 "IMG_0001.jpg" (picture), att2 "Angebot.pdf" (PDF, 2 pages), att3 "liste.csv" (text file)`, "only attached the files", "att2 Angebot.pdf"} {
				if !strings.Contains(sent, want) {
					t.Errorf("the request lacks %q", want)
				}
			}
			if strings.Contains(sent, "bee-file:") {
				t.Error("a mark was sent in place of a file")
			}

			// the next question sends the same bytes, also after a restart; the database holds none
			first := r.fake.Requests()[0]
			r.restart(t)
			noError(t, "the next question", h.olga.ask(t, conv, "Und sonst?", nil))
			reqs := r.fake.Requests()
			second := reqs[len(reqs)-1]
			i := bytes.Index(first, []byte("/9j/"))
			if i < 0 || !bytes.Contains(second, first[i:i+bytes.IndexByte(first[i:], '"')]) {
				t.Error("the picture is not sent again as it was")
			}
			var stored int
			if err := r.db.QueryRow(`SELECT length(transcript) FROM assistant_conversations WHERE id = ?`, conv).Scan(&stored); err != nil || stored > 100_000 {
				t.Errorf("the stored transcript has %d bytes, %v", stored, err)
			}

			// the page reads the events again and finds the files
			again := h.olga.eventsNow(t, conv)
			if len(again[0].Attachments) != 3 || again[0].Attachments[0].URL != img.URL {
				t.Errorf("after a reload: %+v", again[0])
			}
			raw := h.olga.get(strings.TrimPrefix(img.URL, "/api/v1"))
			if raw.Code != 200 || !bytes.Equal(raw.Body.Bytes(), photo) || raw.Header().Get("Content-Security-Policy") == "" {
				t.Error("raw is not the photo as it was uploaded")
			}
			view := h.olga.get(strings.TrimPrefix(img.ViewURL, "/api/v1"))
			if view.Code != 200 || view.Header().Get("Content-Type") != "image/jpeg" || bytes.Contains(view.Body.Bytes(), []byte(avatartest.GPSMarker)) || view.Body.Len() >= len(photo) {
				t.Error("view is not the picture the model gets")
			}
			if d := h.olga.get(strings.TrimPrefix(doc.URL, "/api/v1")); !strings.HasPrefix(d.Header().Get("Content-Disposition"), "attachment") {
				t.Error("a PDF is not a download")
			}
		})
	}
}

// Files belong to one person, and go with the conversation.
func TestAssistantAttachmentsAreOnesOwn(t *testing.T) {
	r := newAssistantRig(t, says("", "Ja."))
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	f := h.olga.attach(t, "a.jpg", wallPhoto(80, 100))
	path := strings.TrimPrefix(f.URL, "/api/v1")
	for _, form := range []string{"raw", "view"} {
		h.pia.get("/assistant/attachments/"+f.ID+"/"+form).fail(t, 404, "not_found")
		r.anonymous().get("/assistant/attachments/"+f.ID+"/"+form).fail(t, 401, "unauthorized")
	}
	h.pia.delete("/assistant/attachments/"+f.ID).fail(t, 404, "not_found")
	theirs := h.pia.conversation(t)
	h.pia.post("/assistant/conversations/"+theirs+"/messages", map[string]any{"text": "x", "attachments": []string{f.ID}}).fail(t, 422, "file_gone")
	h.olga.get("/assistant/attachments/"+f.ID+"/other").fail(t, 404, "not_found")

	noError(t, "sent", h.olga.ask(t, conv, "Schau", nil, f.ID))
	h.olga.delete("/assistant/attachments/"+f.ID).fail(t, 409, "state")

	// a conversation that continues this one has the files too, and they outlive this one
	var next assistant.View
	h.olga.post("/assistant/conversations", map[string]any{"from": conv}).ok(t, 201, &next)
	h.olga.delete("/assistant/conversations/"+conv).ok(t, 204, nil)
	h.olga.get(path).fail(t, 404, "not_found")
	if n := len(r.files(t)); n != 2 {
		t.Errorf("%d files; the other conversation needs the photo and what the model gets of it", n)
	}
	r.script(calls("nochmal", call("view_attachment", `{"file":"att1"}`)), says("[image image/jpeg 80x100]", "Eine Wand."))
	evs := h.olga.ask(t, next.ID, "Schau nochmal", nil)
	if eventText(evs) != "Eine Wand." {
		t.Errorf("in the next conversation: %s %q", eventKinds(evs), eventText(evs))
	}
	h.olga.delete("/assistant/conversations/"+next.ID).ok(t, 204, nil)
	if left := r.files(t); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}

	// one removed before it is sent, and one that is never sent
	f = h.olga.attach(t, "b.txt", []byte("Text"))
	h.olga.delete("/assistant/attachments/"+f.ID).ok(t, 204, nil)
	h.olga.attach(t, "c.txt", []byte("Text"))
	if err := r.api.cleanUploads(ctx()); err != nil || len(r.files(t)) != 1 {
		t.Errorf("a fresh one was swept: %v %v", err, r.files(t))
	}
	if _, err := r.db.Exec(`UPDATE assistant_attachments SET created_at = '2020-01-01T00:00:00.000Z'`); err != nil {
		t.Fatal(err)
	}
	if err := r.api.cleanUploads(ctx()); err != nil || len(r.files(t)) != 0 || dbtest.Count(t, r.db, `SELECT count(*) FROM assistant_attachments`) != 0 {
		t.Errorf("one never sent stays: %v %v", err, r.files(t))
	}
}

func TestAssistantAttachmentsRefused(t *testing.T) {
	r := newAssistantRig(t, says("", "Ja."))
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	up := func(name string, data []byte) *testResponse {
		return h.olga.upload("/assistant/attachments", nil, name, data)
	}
	up("a.docx", []byte("PK\x03\x04 word")).fail(t, 422, "file_type")
	up("a.jpg", []byte("\xff\xd8\xff\xe0 no picture")).fail(t, 422, "file_broken")
	up("a.heic", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")).fail(t, 422, "file_heic")
	up("a.pdf", append([]byte("/Encrypt 1 0 R "), testPDF...)).fail(t, 422, "file_locked")
	up("a.txt", nil).fail(t, 422, "file_empty")
	up("a.txt", bytes.Repeat([]byte("x"), 1<<20+1)).fail(t, 413, "too_large") // the test's limit is 1 MB
	if left := r.files(t); len(left) != 0 {
		t.Errorf("refused files stay: %v", left)
	}

	var ids []string
	for i := range assistant.MaxAttachments + 1 {
		ids = append(ids, h.olga.attach(t, fmt.Sprintf("%d.txt", i), []byte("Text")).ID)
	}
	path := "/assistant/conversations/" + conv + "/messages"
	h.olga.post(path, map[string]any{"attachments": ids}).fail(t, 422, "files_many")
	h.olga.post(path, map[string]any{"attachments": []string{ids[0], ids[0]}}).fail(t, 422, "invalid")
	h.olga.post(path, map[string]any{"attachments": []string{"nope"}}).fail(t, 422, "file_gone")
	h.olga.post(path, map[string]any{"text": " "}).fail(t, 422, "invalid")

	// a server of one's own: nothing until an admin says that its model can look at pictures
	r.inst.set(func(i *testInstance) { i.kind = llm.KindCompatible })
	up("a.txt", []byte("Text")).fail(t, 409, "off")
	r.inst.set(func(i *testInstance) { i.pictures = true })
	photo := h.olga.attach(t, "a.jpg", wallPhoto(80, 100))
	doc := h.olga.attach(t, "a.pdf", testPDF)
	h.olga.post(path, map[string]any{"attachments": []string{doc.ID}}).fail(t, 422, "file_type")
	r.inst.set(func(i *testInstance) { i.kind = llm.KindAnthropic })
	local := h.olga.conversation(t)
	noError(t, "a picture", h.olga.ask(t, local, "Schau", nil, photo.ID))
}

// After a rollover the model has the files' names, not the files; it can look at one again, once.
func TestAssistantAttachmentsAndRollover(t *testing.T) {
	for _, kind := range []string{llm.KindAnthropic, llm.KindOpenAI} {
		t.Run(kind, func(t *testing.T) {
			bounds(t, 12_000, 1_000_000, 1_000_000, time.Hour)
			r := newAssistantRig(t)
			r.meter = true
			r.inst.set(func(i *testInstance) { i.kind = kind })
			h := newHousehold(t, r)
			conv := h.olga.conversation(t)
			photo := h.olga.attach(t, "bon.jpg", wallPhoto(600, 800))
			r.script(thinks("[image image/jpeg 600x800]", "Ein Bon."), thinks("", "Gut."))
			evs := h.olga.ask(t, conv, "Was ist das?", nil, photo.ID)
			if eventText(evs) != "Ein Bon." {
				t.Fatalf("%s %q", eventKinds(evs), eventText(evs))
			}
			bounds(t, 100, 1_000_000, 1_000_000, time.Hour)
			r.script(calls("Und der Preis", call("view_attachment", `{"file":"att1"}`), call("view_attachment", `{"file":"att1"}`)), thinks("result:view_attachment att1", "12 €."), thinks("", "?"))
			evs = h.olga.ask(t, conv, "Und der Preis?", nil)
			if rolled(evs) != "length" || eventText(evs) != "12 €." {
				t.Fatalf("%s %q", eventKinds(evs), eventText(evs))
			}
			reqs := r.fake.Requests()
			told, looked := string(reqs[len(reqs)-2]), string(reqs[len(reqs)-1])
			if strings.Contains(told, "/9j/") || !strings.Contains(told, `attached to this message: att1 \"bon.jpg\" (picture); what is in them was set aside`) {
				t.Error("the new session: the picture, or not its name")
			}
			if n := strings.Count(looked, "/9j/"); n != 1 || !strings.Contains(looked, "is in this conversation already") {
				t.Errorf("the picture was shown %d times", n)
			}
			// the bytes count too, whatever the tokens say
			bounds(t, 1_000_000, 1_000_000, 1_000_000, time.Hour)
			old := assistant.MaxAttached
			assistant.MaxAttached = photo.Size
			defer func() { assistant.MaxAttached = old }()
			other := h.olga.attach(t, "zwei.jpg", wallPhoto(600, 801))
			r.script(thinks("", "Noch einer."))
			if evs = h.olga.ask(t, conv, "Und das?", nil, other.ID); rolled(evs) != "length" {
				t.Errorf("too much for one request, and no rollover: %s", eventKinds(evs))
			}
			if n := strings.Count(string(r.fake.Requests()[len(r.fake.Requests())-1]), "/9j/"); n != 1 {
				t.Errorf("%d pictures in the new session", n)
			}
		})
	}
}

// A message that failed is sent again with its files, which the model then gets once; a
// conversation from before there were attachments takes them.
func TestAssistantAttachmentsSentAgain(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	f := h.olga.attach(t, "wand.jpg", wallPhoto(300, 400))
	r.script(fakellm.Rule{When: "", Reply: fakellm.Reply{Status: 500, Error: "down"}})
	if evs := h.olga.ask(t, conv, "Schau", nil, f.ID); errorCode(evs) != llm.CodeProvider {
		t.Fatalf("%s", eventKinds(evs))
	}
	r.script(thinks("", "Da."))
	noError(t, "again", h.olga.ask(t, conv, "Schau", nil, f.ID))
	if n := strings.Count(string(r.fake.Requests()[len(r.fake.Requests())-1]), "/9j/"); n != 1 {
		t.Errorf("the picture was sent %d times", n)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM assistant_attachments`); n != 1 {
		t.Errorf("%d attachments", n)
	}

	// too long for the model: that is said about the files
	r.window = 2000
	r.script(says("", "?"))
	long := h.olga.attach(t, "lang.txt", bytes.Repeat([]byte("Wort "), 20_000))
	if evs := h.olga.ask(t, h.olga.conversation(t), "Lies", nil, long.ID); errorCode(evs) != "files_long" {
		t.Errorf("%s", eventKinds(evs))
	}
	r.window = 0

	// begun without the tools for files, as an earlier version did
	r.script(thinks("", "Hallo."))
	old := h.olga.conversation(t)
	r.inst.set(func(i *testInstance) { i.kind = llm.KindCompatible })
	noError(t, "without files", h.olga.ask(t, old, "Hallo", nil))
	if r.declaredChat("view_attachment") {
		t.Fatal("the tool is declared where nothing can be attached")
	}
	r.inst.set(func(i *testInstance) { i.pictures = true })
	noError(t, "a question", h.olga.ask(t, old, "Und?", nil))
	if r.declaredChat("view_attachment") {
		t.Error("the prefix changed without need")
	}
	g := h.olga.attach(t, "neu.jpg", wallPhoto(300, 400))
	evs := h.olga.ask(t, old, "Schau", nil, g.ID)
	noError(t, "the first file", evs)
	if !r.declaredChat("view_attachment") || strings.Contains(eventKinds(evs), "fresh") {
		t.Errorf("the tools for files: %s", eventKinds(evs))
	}
}

func (r *assistantRig) declaredChat(tool string) bool {
	return strings.Contains(string(r.fake.Requests()[len(r.fake.Requests())-1]), `"name":"`+tool+`"`)
}

// An attachment becomes a file of a task, as the person who asks, and an undo takes it away again.
func TestAssistantFilesAnAttachment(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	photo := wallPhoto(300, 400)
	f := h.olga.attach(t, "IMG_1.jpeg", photo)
	r.script(says("", "Ja."))
	h.olga.ask(t, conv, "Schau", nil, f.ID)
	evs := r.propose(t, h.olga, conv, "Foto ablegen", `{"op":"add_attachment","task":"BAD-2","file":"att1","name":"Wand vorher 24.12."}`)
	p := lastProposal(evs)
	if p.State != assistant.Proposed || p.Items[0].Title != "Wand vorher 24.12.jpeg" {
		t.Fatalf("%+v", p)
	}
	h.olga.proposalAction(t, conv, p.ID, "apply", 200)
	files := func() []attachmentJSON {
		var task struct{ Attachments []attachmentJSON }
		h.pia.get("/tasks/2").ok(t, 200, &task)
		return task.Attachments
	}
	got := files()
	if len(got) != 1 || got[0].Filename != p.Items[0].Title || got[0].Uploader.ID != h.olga.ID {
		t.Fatalf("%+v", got)
	}
	if raw := h.pia.get(strings.TrimPrefix(got[0].URL, "/api/v1")); !bytes.Equal(raw.Body.Bytes(), photo) {
		t.Error("the task has not the photo as it was uploaded")
	}
	res := h.pia.get("/tasks/2/activity").ok(t, 200, nil)
	if !strings.Contains(res.Body.String(), `"via":"assistant"`) {
		t.Error("the history does not say who proposed it")
	}
	// the file on the task is a copy: it stays when the conversation goes, here it is undone first
	if u := h.olga.proposalAction(t, conv, p.ID, "undo", 200); u.State != assistant.Undone || len(files()) != 0 {
		t.Errorf("undo: %+v", u)
	}
	p = lastProposal(r.propose(t, h.olga, conv, "Foto ablegen", `{"op":"add_attachment","task":"BAD-2","file":"att1"}`))
	h.olga.proposalAction(t, conv, p.ID, "apply", 200)
	h.olga.delete("/assistant/conversations/"+conv).ok(t, http.StatusNoContent, nil)
	got = files()
	if len(got) != 1 || h.pia.get(strings.TrimPrefix(got[0].URL, "/api/v1")).Code != 200 {
		t.Errorf("after the conversation is gone: %+v", got)
	}
}

func TestAssistantFileNames(t *testing.T) {
	for _, c := range [][3]string{{"Angebot", ".pdf", "Angebot.pdf"}, {"Angebot.pdf", ".pdf", "Angebot.pdf"}, {"Wand.jpeg", ".jpg", "Wand.jpg"}, {"Angebot Nr. 12", ".pdf", "Angebot Nr. 12.pdf"}, {"Bon 24.12.2026", ".jpg", "Bon 24.12.2026.jpg"}} {
		if got := withEnding(c[0], c[1]); got != c[2] {
			t.Errorf("%q with %q: %q", c[0], c[1], got)
		}
	}
}

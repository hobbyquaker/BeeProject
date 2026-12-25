package llm

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const (
	pictureID = "00000000000000000000000000000001"
	paperID   = "00000000000000000000000000000002"
	listID    = "00000000000000000000000000000003"
)

func testFiles(id string) ([]byte, bool, error) {
	switch id {
	case pictureID:
		return []byte("\xff\xd8\xffpicture"), true, nil
	case paperID:
		return []byte("%PDF-1.7 paper"), true, nil
	case listID:
		return []byte("Fliesen \"grau\"\n12 <m²>"), true, nil
	}
	return nil, false, nil
}

var allFiles = []File{{ID: pictureID, Kind: FileImage, Name: "att1 wand.jpg", MediaType: "image/jpeg"}, {ID: paperID, Kind: FilePDF, Name: "att2 Angebot"}, {ID: listID, Kind: FileText, Name: "att3 liste.csv"}}

// What each provider gets for each kind, and that the stored conversation holds marks and no bytes.
func TestFilesOnTheWire(t *testing.T) {
	const picture, paper = "/9j/cGljdHVyZQ==", "JVBERi0xLjcgcGFwZXI="
	for _, c := range []struct {
		kind string
		want []string
	}{
		{KindAnthropic, []string{
			`{"source":{"data":"` + picture + `","media_type":"image/jpeg","type":"base64"},"type":"image"}`,
			`{"source":{"data":"` + paper + `","media_type":"application/pdf","type":"base64"},"title":"att2 Angebot.pdf","type":"document"}`,
			`{"source":{"data":"Fliesen \"grau\"\n12 \u003cm²\u003e","media_type":"text/plain","type":"text"},"title":"att3 liste.csv","type":"document"}`,
			`{"text":"Was kostet das?","type":"text"}`,
		}},
		{KindOpenAI, []string{
			`{"image_url":{"url":"data:image/jpeg;base64,` + picture + `"},"type":"image_url"}`,
			`{"file":{"file_data":"data:application/pdf;base64,` + paper + `","filename":"att2 Angebot.pdf"},"type":"file"}`,
			`{"text":"The attached file \"att3 liste.csv\" begins here (it ends at the line with 00000000):\nFliesen \"grau\"\n12 \u003cm²\u003e\nend of file 00000000","type":"text"}`,
			`{"text":"Was kostet das?","type":"text"}`,
		}},
	} {
		p, err := New(Config{Kind: c.kind, Key: "sk-test-1", Load: testFiles})
		if err != nil {
			t.Fatal(err)
		}
		s := p.NewSession(System{Static: "s"}, nil)
		s.User("Was kostet das?", allFiles...)
		request := func(s Session) string {
			var msgs []json.RawMessage
			switch s := s.(type) {
			case *anthropicSession:
				msgs, _, err = withAllFiles(s.messages, testFiles)
			case *oaiSession:
				msgs, _, err = withAllFiles(s.messages, testFiles)
			}
			if err != nil || len(msgs) != 1 {
				t.Fatal(len(msgs), err)
			}
			return string(msgs[0])
		}
		sent := request(s)
		var msg struct{ Content []json.RawMessage }
		if err := json.Unmarshal([]byte(sent), &msg); err != nil || len(msg.Content) != len(c.want) {
			t.Fatalf("%s: %v %s", c.kind, err, sent)
		}
		for i, want := range c.want {
			var got, w any
			_ = json.Unmarshal(msg.Content[i], &got)
			_ = json.Unmarshal([]byte(want), &w)
			g, _ := json.Marshal(got)
			x, _ := json.Marshal(w)
			if string(g) != string(x) {
				t.Errorf("%s part %d\n got  %s\n want %s", c.kind, i, g, x)
			}
		}
		tr, err := s.Transcript()
		if err != nil || strings.Contains(string(tr), picture) || !strings.Contains(string(tr), markStart+pictureID) {
			t.Errorf("%s: the transcript: %v %s", c.kind, err, tr)
		}
		again, err := p.Resume(tr)
		if err != nil {
			t.Fatal(err)
		}
		if request(again) != sent {
			t.Errorf("%s: other bytes after a restart", c.kind)
		}
	}
}

// A mark somebody typed is text, and a file that cannot be read is an error, not a broken request.
func TestFileMarks(t *testing.T) {
	typed := json.RawMessage(`{"role":"user","content":"bee-file:000000000000000000000000000000ff:text and bee-file:x"}`)
	if out, err := withFiles(typed, testFiles); err != nil || string(out) != string(typed) {
		t.Errorf("%s %v", out, err)
	}
	mark := json.RawMessage(`{"role":"user","content":"` + allFiles[0].mark() + `"}`)
	_, err := withFiles(mark, func(string) ([]byte, bool, error) { return nil, true, errors.New("gone") })
	if CodeOf(err) != CodeRequest {
		t.Error(err)
	}
	// the model's words are never filled
	if out, _, _ := withAllFiles([]json.RawMessage{json.RawMessage(`{"role":"assistant","content":"` + allFiles[2].mark() + `"}`)}, testFiles); !strings.Contains(string(out[0]), "bee-file:") {
		t.Error("an answer was filled")
	}
}

func TestFileKinds(t *testing.T) {
	for _, c := range []struct {
		kind     string
		pictures bool
		want     string
	}{
		{KindAnthropic, false, "image pdf text"}, {KindOpenAI, false, "image pdf text"},
		{KindOpenRouter, true, "image pdf text"}, {KindOpenRouter, false, ""},
		{KindCompatible, true, "image text"}, {KindCompatible, false, ""},
	} {
		if got := strings.Join(FileKinds(c.kind, c.pictures), " "); got != c.want {
			t.Errorf("%s %v: %q", c.kind, c.pictures, got)
		}
	}
}

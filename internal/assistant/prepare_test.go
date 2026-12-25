package assistant

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/avatar/avatartest"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// pdf is a small document with so many pages; packed puts the page objects into a compressed
// object stream, as most programs do.
func pdf(pages int, packed bool, trailer string) []byte {
	var objs strings.Builder
	objs.WriteString("<</Type/Pages/Count 1>>\n")
	for range pages {
		objs.WriteString("<</Type /Page/Parent 2 0 R>>\n")
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	if packed {
		b.WriteString("5 0 obj <</Type/ObjStm/N 9/First 40/Filter/FlateDecode>> stream\r\n")
		z := zlib.NewWriter(&b)
		z.Write([]byte(objs.String())) //nolint:errcheck
		z.Close()
		b.WriteString("\nendstream endobj\n")
	} else {
		b.WriteString(objs.String())
	}
	b.WriteString("trailer <</Root 1 0 R" + trailer + ">>\n%%EOF")
	return b.Bytes()
}

func codeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return fmt.Sprint(err)
}

func TestPrepare(t *testing.T) {
	var small bytes.Buffer
	if err := png.Encode(&small, avatartest.Quadrants(60, 40)); err != nil {
		t.Fatal(err)
	}
	huge := append([]byte(nil), small.Bytes()...)
	copy(huge[16:], []byte{0, 0, 0x40, 0, 0, 0, 0x40, 0}) // says 16384×16384
	for _, c := range []struct {
		name string
		data []byte
		code string // refused with it
		kind string
		// text is what the model gets of a text; "" the original
		text  string
		pages int
	}{
		{name: "png", data: small.Bytes(), kind: llm.FileImage},
		{name: "png of too many pixels", data: huge, code: CodeFileBroken}, // the checksum does not fit any more
		{name: "damaged picture", data: small.Bytes()[:60], code: CodeFileBroken},
		{name: "heic", data: []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), code: CodeFileHEIC},
		{name: "pdf", data: pdf(3, false, ""), kind: llm.FilePDF, pages: 3},
		{name: "packed pdf", data: pdf(12, true, ""), kind: llm.FilePDF, pages: 12},
		{name: "a manual", data: pdf(MaxPDFPages+1, true, ""), code: CodeFilePages},
		{name: "locked pdf", data: pdf(1, false, "/Encrypt 9 0 R"), code: CodeFileLocked},
		{name: "text", data: []byte("Fliesen; 12,50 €\n"), kind: llm.FileText},
		{name: "json", data: []byte(`{"a": 1}`), kind: llm.FileText},
		{name: "windows-1252", data: []byte("Gr\xfc\xdfe; 5 \x80"), kind: llm.FileText, text: "Grüße; 5 €"},
		{name: "utf-16", data: []byte("\xff\xfeA\x00\xfc\x00"), kind: llm.FileText, text: "Aü"},
		{name: "byte order mark", data: []byte("\xef\xbb\xbfName;Preis"), kind: llm.FileText, text: "Name;Preis"},
		{name: "long text", data: bytes.Repeat([]byte("x"), MaxTextFile+1), code: CodeFileLong},
		{name: "empty", data: nil, code: CodeFileEmpty},
		{name: "blank", data: []byte(" \n\t"), code: CodeFileEmpty},
		{name: "rtf", data: []byte(`{\rtf1 hello}`), code: CodeFileType},
		{name: "docx", data: []byte("PK\x03\x04 word/document.xml"), code: CodeFileType},
		{name: "mp4", data: []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), code: CodeFileType},
		{name: "program", data: []byte("\x7fELF\x02\x01\x01\x00\x00\x00"), code: CodeFileType},
	} {
		p, err := Prepare(c.data)
		if c.code != "" {
			if codeOf(err) != c.code {
				t.Errorf("%s: %v, want %s", c.name, err, c.code)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if p.Kind != c.kind || p.Pages != c.pages || (p.Kind == llm.FileText && string(p.Data) != c.text) {
			t.Errorf("%s: %+v", c.name, p)
		}
	}
}

// A phone's photo: turned upright, scaled down, and nothing of where it was taken.
func TestPreparePhoto(t *testing.T) {
	upright := avatartest.Quadrants(2100, 2800)
	for _, orientation := range []int{1, 6, 5} {
		photo := avatartest.PhoneJPEG(avatartest.Stored(upright, orientation), orientation)
		if !bytes.Contains(photo, []byte(avatartest.GPSMarker)) {
			t.Fatal("the test photo has no place")
		}
		p, err := Prepare(photo)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(p.Data, []byte(avatartest.GPSMarker)) || bytes.Contains(p.Data, []byte("Exif")) {
			t.Error("the place is still in it")
		}
		img, err := jpeg.Decode(bytes.NewReader(p.Data))
		if err != nil {
			t.Fatal(err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		if w != p.Width || h != p.Height || w >= h || max(w, h) > PictureEdge || w*h > PictureArea || w*h < PictureArea*98/100 {
			t.Errorf("orientation %d: %d×%d (%d×%d)", orientation, w, h, p.Width, p.Height)
		}
		for name, at := range map[string]image.Point{"red": {w / 4, h / 4}, "blue": {w / 4, h * 3 / 4}} {
			r, _, b, _ := img.At(at.X, at.Y).RGBA()
			if (name == "red") != (r > b) {
				t.Errorf("orientation %d: the %s corner is elsewhere", orientation, name)
			}
		}
	}
	if w, h := pictureSize(640, 480); w != 640 || h != 480 {
		t.Errorf("a small picture became %d×%d", w, h)
	}
	if w, h := pictureSize(20000, 200); w != PictureEdge || h != 25 {
		t.Errorf("a panorama became %d×%d", w, h)
	}
}

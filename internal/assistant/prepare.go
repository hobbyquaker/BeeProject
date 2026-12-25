package assistant

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"

	"github.com/hobbyquaker/BeeProject/internal/llm"
	"github.com/hobbyquaker/BeeProject/internal/picture"
)

// What the model gets of an uploaded file. It is made once, when the file is uploaded, and stored:
// the provider wants the same bytes with every request of a conversation (internal/llm/files.go),
// and a file it could not read is refused before anything is sent.

const (
	// MaxPicture is the most pixels of a picture that is read: the 48 megapixels of a phone.
	MaxPicture = 50_000_000
	// PictureEdge and PictureArea bound the picture the model gets. Current Claude models look at a
	// picture with up to 2576 px on its long edge and 4784 patches of 28×28 px; anything larger is
	// scaled down at the provider, so more would only cost time. Both are below what is allowed
	// with many pictures in one request (3000 px).
	PictureEdge = 2576
	PictureArea = 4784 * 28 * 28
	// pictureQuality keeps the small print of a photographed quote legible.
	pictureQuality = 88
	// MaxPDFPages is what every current model takes; a page is 1,500 to 4,500 tokens.
	MaxPDFPages = 100
	// MaxTextFile bounds a text file in bytes: about 60,000 tokens.
	MaxTextFile = 200 << 10
)

// The codes of a file the assistant cannot take; the page has words for them.
const (
	CodeFileType   = "file_type"   // no picture, PDF or text (or none the provider takes)
	CodeFileHEIC   = "file_heic"   // a picture in Apple's format
	CodeFileBroken = "file_broken" // a picture or PDF that cannot be read
	CodeFileLocked = "file_locked" // a PDF with a password
	CodeFilePages  = "file_pages"  // a PDF with too many pages
	CodeFileLong   = "file_long"   // a text that is too long
	CodeFilePixels = "file_pixels" // a picture with too many pixels
	CodeFileEmpty  = "file_empty"
	CodeFileGone   = "file_gone"  // an attachment of a message that is not there any more
	CodeFilesLong  = "files_long" // the provider refused them as too long for the model
	CodeFilesMany  = "files_many" // too many files, or too large together, for one message
)

// Prepared is an uploaded file as the model gets it.
type Prepared struct {
	Kind string
	// ContentType is the original's.
	ContentType string
	// Data is what the model gets; nil: the original as it is.
	Data          []byte
	Width, Height int
	Pages         int
}

// Prepare looks at an uploaded file by its content and makes what the model gets of it.
func Prepare(data []byte) (*Prepared, error) {
	head := data[:min(len(data), 512)]
	sniffed := http.DetectContentType(head)
	switch {
	case len(data) == 0:
		return nil, &Error{CodeFileEmpty, "the file is empty"}
	case sniffed == "image/jpeg", sniffed == "image/png", sniffed == "image/webp", sniffed == "image/gif":
		return preparePicture(data, sniffed)
	case isHEIC(head):
		return nil, &Error{CodeFileHEIC, "a HEIC picture cannot be read here: send it as JPEG"}
	case bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")):
		return preparePDF(data)
	case strings.HasPrefix(sniffed, "text/") && !bytes.HasPrefix(head, []byte(`{\rtf`)):
		return prepareText(data)
	}
	return nil, &Error{CodeFileType, "only pictures (JPEG, PNG, WebP, GIF), PDFs and text files can be read"}
}

// isHEIC recognizes the pictures of an iPhone that were not turned into JPEG.
func isHEIC(head []byte) bool {
	if len(head) < 12 || string(head[4:8]) != "ftyp" {
		return false
	}
	switch string(head[8:12]) {
	case "heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1":
		return true
	}
	return false
}

func preparePicture(data []byte, contentType string) (*Prepared, error) {
	p := &Prepared{Kind: llm.FileImage, ContentType: contentType}
	var out bytes.Buffer
	err := picture.Exclusive(func() error {
		src, orientation, err := picture.Decode(data, MaxPicture)
		if err != nil {
			return err
		}
		b := src.Bounds()
		w, h := pictureSize(b.Dx(), b.Dy())
		img := picture.Upright(picture.Scale(src, b, w, h), orientation)
		p.Width, p.Height = img.Bounds().Dx(), img.Bounds().Dy()
		return jpeg.Encode(&out, img, &jpeg.Options{Quality: pictureQuality})
	})
	switch {
	case errors.Is(err, picture.ErrTooLarge):
		return nil, &Error{CodeFilePixels, fmt.Sprintf("the picture has more than %d megapixels", MaxPicture/1_000_000)}
	case err != nil:
		return nil, &Error{CodeFileBroken, "the picture cannot be read"}
	}
	p.Data = out.Bytes()
	return p, nil
}

// pictureSize is the size a picture is scaled down to; a small one keeps its own.
func pictureSize(w, h int) (int, int) {
	f := min(1, float64(PictureEdge)/float64(max(w, h)), math.Sqrt(PictureArea/(float64(w)*float64(h))))
	if f == 1 {
		return w, h
	}
	return max(1, int(float64(w)*f)), max(1, int(float64(h)*f))
}

var (
	pdfEncrypt = regexp.MustCompile(`/Encrypt\s*(<<|\d+\s+\d+\s+R)`)
	pdfPage    = regexp.MustCompile(`/Type\s*/Page[^s\w]`)
	pdfObjStm  = regexp.MustCompile(`/Type\s*/ObjStm\b`)
)

// preparePDF sends a PDF as it is. It is refused here for what the provider refuses: a password and
// too many pages.
func preparePDF(data []byte) (*Prepared, error) {
	if pdfEncrypt.Match(data) {
		return nil, &Error{CodeFileLocked, "the PDF is protected with a password"}
	}
	pages := pdfPages(data)
	if pages > MaxPDFPages {
		return nil, &Error{CodeFilePages, fmt.Sprintf("the PDF has %d pages; at most %d can be read", pages, MaxPDFPages)}
	}
	return &Prepared{Kind: llm.FilePDF, ContentType: "application/pdf", Pages: pages}, nil
}

// maxInflated bounds what is unpacked of one PDF.
const maxInflated = 32 << 20

// pdfPages counts a PDF's page objects, also those in compressed object streams. 0: not found, the
// provider will say. A file that was edited and kept its old versions may count too many; it is a
// bound against a manual of hundreds of pages, not a page number.
func pdfPages(data []byte) int {
	n := len(pdfPage.FindAllIndex(data, -1))
	left := int64(maxInflated)
	for _, m := range pdfObjStm.FindAllIndex(data, -1) {
		rest := data[m[1]:]
		i := bytes.Index(rest, []byte("stream"))
		if i < 0 || i > 1024 {
			continue
		}
		body := bytes.TrimPrefix(bytes.TrimPrefix(rest[i+len("stream"):], []byte("\r")), []byte("\n"))
		z, err := zlib.NewReader(bytes.NewReader(body))
		if err != nil {
			continue
		}
		plain, _ := io.ReadAll(io.LimitReader(z, left)) // what could be read counts
		left -= int64(len(plain))
		n += len(pdfPage.FindAllIndex(append(plain, ' '), -1))
		if left <= 0 {
			break
		}
	}
	return n
}

// prepareText makes UTF-8 of a text file. Lists from a German Excel come in Windows-1252, some
// programs write UTF-16.
func prepareText(data []byte) (*Prepared, error) {
	p := &Prepared{Kind: llm.FileText, ContentType: "text/plain; charset=utf-8"}
	if len(data) > 2*MaxTextFile {
		return nil, tooLongText()
	}
	text := data
	var err error
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}), bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		text, _, err = transform.Bytes(unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder(), data)
	case !utf8.Valid(data):
		text, err = charmap.Windows1252.NewDecoder().Bytes(data)
	}
	if err != nil {
		return nil, &Error{CodeFileType, "the text cannot be read"}
	}
	text = bytes.TrimPrefix(text, []byte("\ufeff"))
	switch {
	case len(bytes.TrimSpace(text)) == 0:
		return nil, &Error{CodeFileEmpty, "the file is empty"}
	case bytes.ContainsRune(text, 0):
		return nil, &Error{CodeFileType, "only pictures (JPEG, PNG, WebP, GIF), PDFs and text files can be read"}
	case len(text) > MaxTextFile:
		return nil, tooLongText()
	}
	if !bytes.Equal(text, data) {
		p.Data = text
	}
	return p, nil
}

func tooLongText() error {
	return &Error{CodeFileLong, fmt.Sprintf("the text is longer than %d KB", MaxTextFile>>10)}
}

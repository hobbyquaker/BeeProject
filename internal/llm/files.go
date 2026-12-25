package llm

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Files a person attached to a message (item 97): pictures, PDFs and texts, each in the form the
// provider's current interface takes. Checked on 2026-12-25 against
//   - https://platform.claude.com/docs/en/build-with-claude/vision: image blocks in user messages and
//     in tool results; JPEG, PNG, GIF, WebP; 10 MB per image in base64, 8000 px, with more than 20
//     images in a request 3000 px to be safe; current models look at up to 2576 px and 4784 tokens
//     of a picture, others at 1568; pictures before the text;
//   - https://platform.claude.com/docs/en/build-with-claude/pdf-support: document blocks; 128 MB a
//     request, 600 pages, 100 with a model whose window is below 1M tokens; no password;
//   - https://platform.claude.com/docs/en/build-with-claude/citations: document blocks of plain text,
//     with a title;
//   - https://developers.openai.com/api/docs/guides/images-vision: image_url parts, also as data URL;
//   - https://developers.openai.com/api/docs/guides/file-inputs: with chat completions PDFs only, as file
//     parts, 50 MB together; other files are read by the application and sent as a text part;
//   - https://openrouter.ai/docs/guides/overview/multimodal/pdfs: the same file part; a model that
//     reads no PDFs itself gets the text OpenRouter's parser makes of it.
//
// The bytes are not in the transcript. A message holds a mark in their place, and the bytes are put
// there each time a request is sent: a transcript is stored after every step and would otherwise
// carry megabytes to the database each time. What the provider sees must not differ by a byte from
// one request to the next (transcript.go), so Config.Load has to answer the same bytes for as long
// as the conversation lives: prepared files are stored, not made anew.

// The kinds of a file.
const (
	FileImage = "image"
	FilePDF   = "pdf"
	FileText  = "text"
)

// File is an attached file. Its content comes from Config.Load.
type File struct {
	// ID is 32 hexadecimal digits.
	ID   string
	Kind string
	// Name is told to the model where the format has a place for it.
	Name string
	// MediaType of a picture: image/jpeg.
	MediaType string
}

// FileKinds answers which kinds of files a provider takes. For the kinds of provider whose models
// differ, pictures says whether the configured one can look at pictures.
func FileKinds(kind string, pictures bool) []string {
	switch kind {
	case KindAnthropic, KindOpenAI:
		return []string{FileImage, FilePDF, FileText}
	case KindOpenRouter:
		if pictures {
			return []string{FileImage, FilePDF, FileText}
		}
	case KindCompatible:
		// Ollama, LM Studio and vLLM take image_url; the file part for PDFs is OpenAI's own
		if pictures {
			return []string{FileImage, FileText}
		}
	}
	return []string{}
}

// PicturesAsked says whether an admin has to say if a provider's model can look at pictures, and
// what is assumed until they do: with a router or a server of one's own it depends on the model.
func PicturesAsked(kind string) (asked, assumed bool) {
	switch kind {
	case KindOpenRouter:
		return true, true
	case KindCompatible:
		return true, false
	}
	return false, true
}

const markStart = "bee-file:"

// mark is what stands in a message for a file's content.
func (f File) mark() string {
	if f.Kind == FileText {
		return markStart + f.ID + ":text"
	}
	return markStart + f.ID + ":base64"
}

var fileMark = regexp.MustCompile(markStart + `([0-9a-f]{32}):(base64|text)`)

// withFiles puts the files' contents into a message where it has marks. The rest of the message
// stays as it is, byte for byte. A mark of a file nobody knows is text somebody wrote.
func withFiles(raw json.RawMessage, load func(id string) ([]byte, bool, error)) (json.RawMessage, error) {
	if load == nil || !bytes.Contains(raw, []byte(markStart)) {
		return raw, nil
	}
	var out bytes.Buffer
	at := 0
	for _, m := range fileMark.FindAllSubmatchIndex(raw, -1) {
		id, form := string(raw[m[2]:m[3]]), string(raw[m[4]:m[5]])
		data, known, err := load(id)
		if err != nil {
			return nil, &Error{Code: CodeRequest, Msg: "an attached file cannot be read any more: " + err.Error()}
		}
		if !known {
			continue
		}
		out.Write(raw[at:m[0]])
		if form == "text" {
			quoted, _ := json.Marshal(string(data))
			out.Write(quoted[1 : len(quoted)-1])
		} else {
			out.WriteString(base64.StdEncoding.EncodeToString(data))
		}
		at = m[1]
	}
	out.Write(raw[at:])
	return out.Bytes(), nil
}

// withAllFiles is withFiles for a conversation. Only the person's side holds files: what the model
// wrote goes back as it came.
func withAllFiles(msgs []json.RawMessage, load func(id string) ([]byte, bool, error)) (out []json.RawMessage, size int, err error) {
	out = make([]json.RawMessage, len(msgs))
	for i, raw := range msgs {
		if roleOf(raw) != "user" {
			out[i] = raw
		} else if out[i], err = withFiles(raw, load); err != nil {
			return nil, 0, err
		}
		size += len(out[i])
	}
	return out, size, nil
}

func roleOf(raw json.RawMessage) string {
	var m struct {
		Role string `json:"role"`
	}
	_ = json.Unmarshal(raw, &m)
	return m.Role
}

// sendTime is what a request's idle timeout gets on top for its size: attached files have to go up a
// household's line first (256 KB/s is a slow one).
func sendTime(size int) time.Duration {
	return time.Duration(size/(256<<10)) * time.Second
}

// MaxFileTitle bounds the name of a file as the provider gets it.
const MaxFileTitle = 100

func (f File) title() string {
	name := strings.Join(strings.Fields(f.Name), " ")
	if r := []rune(name); len(r) > MaxFileTitle {
		name = string(r[:MaxFileTitle-1]) + "…"
	}
	if f.Kind == FilePDF && !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name += ".pdf" // OpenAI goes by the ending
	}
	return name
}

// textPart is a text file for a format that has no place for one: a text part that says where the
// file begins and ends. The mark in the end line keeps a file from ending itself.
func (f File) textPart() string {
	return fmt.Sprintf("The attached file %q begins here (it ends at the line with %s):\n%s\nend of file %s", f.title(), f.ID[:8], f.mark(), f.ID[:8])
}

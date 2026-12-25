package fakellm

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg" // the types a picture may have
	_ "image/png"
	"net/http"
	"regexp"
	"strings"
)

// Attached files, as the providers take them: pictures and documents in Anthropic's content blocks
// and tool results, image_url and file parts in the chat format. The fake looks into them like the
// real ones: what is not what it says it is, or larger than allowed, is refused with a 400.

// shownPrefix begins the message the chat adapter sends after a tool's answer that shows files.
const shownPrefix = "(from BeeProject) "

// Bounds of the real API: 10 MB per picture as base64, 8000 px, 3000 px to be safe with more than
// 20 pictures in a request.
const (
	maxPicture  = 10 << 20
	maxEdge     = 8000
	maxEdgeMany = 3000
	manyFrom    = 20
)

// content is a file as a request holds it.
type content struct {
	kind      string // image, pdf, text
	mediaType string
	data      string // base64, or a text
	name      string
}

func contentOf(b block) (content, bool) {
	switch b.Type {
	case "image", "document":
		var src struct {
			Type      string `json:"type"`
			MediaType string `json:"media_type"`
			Data      string `json:"data"`
		}
		_ = json.Unmarshal(b.Source, &src)
		kind := "image"
		if b.Type == "document" {
			kind = map[string]string{"base64": "pdf", "text": "text"}[src.Type]
		}
		return content{kind, src.MediaType, src.Data, b.Title}, true
	case "image_url", "file":
		var img struct {
			URL string `json:"url"`
		}
		var file struct {
			Name string `json:"filename"`
			Data string `json:"file_data"`
		}
		_ = json.Unmarshal(b.ImageURL, &img)
		_ = json.Unmarshal(b.File, &file)
		c := content{kind: "image", name: file.Name}
		url := img.URL
		if b.Type == "file" {
			c.kind, url = "pdf", file.Data
		}
		c.mediaType, c.data, _ = strings.Cut(strings.TrimPrefix(url, "data:"), ";base64,")
		return c, true
	}
	return content{}, false
}

// seen is a file as a line rules can match.
func seen(b block) string {
	c, ok := contentOf(b)
	if !ok {
		return ""
	}
	switch c.kind {
	case "image":
		raw, _ := base64.StdEncoding.DecodeString(c.data)
		cfg, _, _ := image.DecodeConfig(bytes.NewReader(raw))
		return fmt.Sprintf("[image %s %dx%d]", c.mediaType, cfg.Width, cfg.Height)
	case "pdf":
		return "[pdf " + c.name + "]"
	}
	return "[text " + c.name + "] " + c.data
}

// badFile answers why a request's files are refused ("" when they are fine).
func badFile(body []byte) string {
	var req request
	_ = json.Unmarshal(body, &req)
	var all []content
	for _, m := range req.Messages {
		if m.Role == "assistant" {
			continue
		}
		var blocks []block
		if json.Unmarshal(m.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			if b.Type == "tool_result" {
				var inner []block
				_ = json.Unmarshal(b.Content, &inner)
				for _, i := range inner {
					if c, ok := contentOf(i); ok {
						all = append(all, c)
					}
				}
			}
			if c, ok := contentOf(b); ok {
				all = append(all, c)
			}
		}
	}
	pictures := 0
	for _, c := range all {
		if c.kind == "image" {
			pictures++
		}
	}
	for _, c := range all {
		if c.kind == "text" {
			if c.mediaType != "text/plain" || strings.TrimSpace(c.data) == "" {
				return "messages: document: text is empty or not text/plain"
			}
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(c.data)
		if err != nil || len(raw) == 0 {
			return "messages: source.base64: invalid base64 data"
		}
		if got := http.DetectContentType(raw); got != c.mediaType {
			return fmt.Sprintf("messages: the file was specified using the %s media type, but appears to be a %s", c.mediaType, got)
		}
		if c.kind == "pdf" {
			if c.mediaType != "application/pdf" {
				return "messages: The PDF specified was not valid."
			}
			continue
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		switch edge := max(cfg.Width, cfg.Height); {
		case err != nil:
			return "messages: Could not process image"
		case len(c.data) > maxPicture:
			return "messages: image exceeds 10 MB maximum"
		case edge > maxEdge, pictures > manyFrom && edge > maxEdgeMany:
			return "messages: image dimensions exceed the maximum allowed size (many-image requests: 3000 pixels)"
		}
	}
	return ""
}

var longBase64 = regexp.MustCompile(`[A-Za-z0-9+/]{1000}[A-Za-z0-9+/]+={0,2}`)

// light replaces the files in a request by something of the length their tokens have at four bytes
// each (a large picture: 4784), different for different files.
func light(body []byte) []byte {
	return longBase64.ReplaceAllFunc(body, func(data []byte) []byte {
		sum := sha256.Sum256(data)
		n := min(len(data), 4*4784)
		return bytes.Repeat([]byte(hex.EncodeToString(sum[:])), n/64+1)[:n]
	})
}

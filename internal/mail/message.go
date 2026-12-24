package mail

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/quotedprintable"
	netmail "net/mail"
	"strings"
	"time"
	"unicode"
)

// Message is an e-mail with a text and an HTML part.
type Message struct {
	From    netmail.Address
	To      netmail.Address
	Subject string
	Date    time.Time
	// ID is the Message-ID without the angle brackets, References that of the thread it belongs
	// to (empty: none).
	ID         string
	References string
	// UnsubscribeURL becomes List-Unsubscribe with one-click (RFC 8058); empty: none.
	UnsubscribeURL string
	Text, HTML     string
}

// headerText makes a value safe for a header: one line, no control characters. Names and titles
// come from users, and a line break in one of them must never start a header of its own.
func headerText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func address(a netmail.Address) string {
	a.Name = headerText(a.Name)
	return a.String() // encodes the name, quotes what needs it
}

// validAddress reports whether s is a single plain address (local@domain) that is safe to hand
// to a mail server and to write into a header.
func validAddress(s string) bool {
	if s == "" || len(s) > 254 || strings.ContainsAny(s, " \t\r\n<>,;\"") {
		return false
	}
	a, err := netmail.ParseAddress(s)
	return err == nil && a.Address == s
}

// NewID makes a Message-ID (without brackets) for the host of this instance.
func NewID(prefix, host string) string {
	b := make([]byte, 12)
	rand.Read(b) //nolint:errcheck // never fails
	return fmt.Sprintf("%s.%s@%s", prefix, hex.EncodeToString(b), host)
}

// Bytes returns the message as it goes over the wire: CRLF line ends, multipart/alternative with
// both parts quoted-printable in UTF-8.
func (m *Message) Bytes() []byte {
	var b bytes.Buffer
	header := func(name, value string) {
		b.WriteString(name + ": " + value + "\r\n")
	}
	bnd := make([]byte, 16)
	rand.Read(bnd) //nolint:errcheck // never fails
	boundary := "bee-" + hex.EncodeToString(bnd)

	header("From", address(m.From))
	header("To", address(m.To))
	// An encoded word is at most 75 characters; a long subject becomes several, one per line.
	header("Subject", strings.ReplaceAll(mime.QEncoding.Encode("utf-8", headerText(m.Subject)), " =?", "\r\n =?"))
	header("Date", m.Date.Format(time.RFC1123Z))
	header("Message-ID", "<"+m.ID+">")
	if m.References != "" {
		header("In-Reply-To", "<"+m.References+">")
		header("References", "<"+m.References+">")
	}
	header("MIME-Version", "1.0")
	// Automatic mail: no out-of-office answers, please.
	header("Auto-Submitted", "auto-generated")
	header("X-Auto-Response-Suppress", "All")
	if m.UnsubscribeURL != "" {
		header("List-Unsubscribe", "<"+m.UnsubscribeURL+">")
		header("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
	}
	header("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")

	part := func(contentType, body string) {
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: " + contentType + "; charset=utf-8\r\n")
		b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
		w := quotedprintable.NewWriter(&b)
		w.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n"))) //nolint:errcheck // a buffer
		w.Close()                                                                                 //nolint:errcheck
		b.WriteString("\r\n")
	}
	part("text/plain", m.Text)
	part("text/html", m.HTML)
	b.WriteString("--" + boundary + "--\r\n")
	return b.Bytes()
}

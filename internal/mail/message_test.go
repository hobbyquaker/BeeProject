package mail

import (
	netmail "net/mail"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/mail/mailtest"
)

func TestMessage(t *testing.T) {
	long := "„Umbau Dachgeschoss: Gästezimmer – Vorhänge montieren und streichen“ – Käte hat kommentiert und noch etwas mehr geschrieben"
	m := Message{
		From:    netmail.Address{Name: "BeeProject", Address: "bee@example.test"},
		To:      netmail.Address{Name: "Käte Müller", Address: "kaete@example.test"},
		Subject: long, Date: time.Date(2027, 1, 12, 7, 0, 0, 0, time.UTC), ID: "x.1@bee.test", References: "task-7@bee.test",
		UnsubscribeURL: "https://bee.test/api/v1/mail/unsubscribe?token=abc",
		Text:           "Hallo Käte,\n\nzwei Zeilen = fertig.\n" + strings.Repeat("lang ", 40) + "\n",
		HTML:           "<p>Hallo Käte &amp; Co</p>",
	}
	raw := m.Bytes()
	if strings.Contains(strings.ReplaceAll(string(raw), "\r\n", ""), "\n") {
		t.Error("a bare line feed in the message")
	}
	for _, line := range strings.Split(string(raw), "\r\n") {
		// 78 is the recommended length; headers may pass it by a word, 998 is the limit.
		if len(line) > 100 && !strings.HasPrefix(line, "List-Unsubscribe") {
			t.Errorf("line of %d characters: %s", len(line), line)
		}
	}
	p := mailtest.Message{Data: raw}.Parse(t)
	if p.Subject != long {
		t.Errorf("subject %q", p.Subject)
	}
	if to, err := p.Header.AddressList("To"); err != nil || len(to) != 1 || to[0].Name != "Käte Müller" || to[0].Address != "kaete@example.test" {
		t.Errorf("to: %v %v", to, err)
	}
	if p.Text != m.Text || p.HTML != m.HTML {
		t.Errorf("text %q\nhtml %q", p.Text, p.HTML)
	}
	for name, want := range map[string]string{
		"Message-Id": "<x.1@bee.test>", "References": "<task-7@bee.test>", "In-Reply-To": "<task-7@bee.test>",
		"List-Unsubscribe": "<https://bee.test/api/v1/mail/unsubscribe?token=abc>", "List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		"Auto-Submitted": "auto-generated", "Mime-Version": "1.0", "Date": "Tue, 12 Jan 2027 07:00:00 +0000",
	} {
		if got := p.Header.Get(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// Names and titles come from users. Whatever they contain, they stay inside their header.
func TestMessageHeaderInjection(t *testing.T) {
	for _, evil := range []string{
		"Fliesen\r\nBcc: eve@example.org", "Fliesen\nBcc: eve@example.org", "Fliesen\rBcc: eve@example.org",
		"Fliesen\u2028Bcc: eve@example.org", "Fliesen\r\n\r\n<script>alert(1)</script>", "Fliesen\x00\x0b\r\n Bcc: eve@example.org",
	} {
		m := Message{From: netmail.Address{Name: evil, Address: "bee@example.test"}, To: netmail.Address{Name: evil, Address: "olga@example.test"},
			Subject: evil, Date: time.Now(), ID: "x@bee.test", Text: "text", HTML: "<p>html</p>"}
		p := mailtest.Message{Data: m.Bytes()}.Parse(t)
		if len(p.Header["Bcc"]) != 0 {
			t.Errorf("%q: a Bcc header appeared", evil)
		}
		if !strings.HasPrefix(p.Subject, "Fliesen") || strings.ContainsAny(p.Subject, "\r\n") {
			t.Errorf("%q: subject %q", evil, p.Subject)
		}
		if to, err := p.Header.AddressList("To"); err != nil || len(to) != 1 || to[0].Address != "olga@example.test" {
			t.Errorf("%q: to %v %v", evil, to, err)
		}
		if p.Text != "text\n" && p.Text != "text" {
			t.Errorf("%q: the body moved: %q", evil, p.Text)
		}
	}
}

func TestValidAddress(t *testing.T) {
	for addr, want := range map[string]bool{
		"olga@example.test": true, "o.l+ga@sub.example.test": true,
		"": false, "olga": false, "Olga <olga@example.test>": false, "a@example.test, b@example.test": false,
		"olga@example.test\r\nRCPT TO:<eve@example.org>": false, "olga @example.test": false, "<olga@example.test>": false,
	} {
		if got := validAddress(addr); got != want {
			t.Errorf("validAddress(%q) = %v", addr, got)
		}
	}
}

func TestToken(t *testing.T) {
	s := NewSigner([]byte("0123456789abcdef0123456789abcdef"))
	tok := s.Token(42, "bundle")
	if id, kind, ok := s.Verify(tok); !ok || id != 42 || kind != "bundle" {
		t.Fatalf("Verify = %d %q %v", id, kind, ok)
	}
	if strings.ContainsAny(tok, "+/= &?#") {
		t.Errorf("token %q needs escaping in a URL", tok)
	}
	sig := tok[strings.LastIndexByte(tok, '.'):]
	for name, forged := range map[string]string{
		"another user": "v1.43.bundle" + sig, "another kind": "v1.42.digest" + sig, "no signature": "v1.42.bundle", "empty signature": "v1.42.bundle.",
		"empty": "", "garbage": "....", "another version": "v2.42.bundle" + sig, "truncated": tok[:len(tok)-1], "long": tok + strings.Repeat("A", 300),
		"another key": NewSigner([]byte("another key another key another k")).Token(42, "bundle"),
	} {
		if id, kind, ok := s.Verify(forged); ok {
			t.Errorf("%s: accepted as %d %q", name, id, kind)
		}
	}
	if _, _, ok := (Signer{}).Verify(Signer{}.Token(42, "bundle")); ok {
		t.Error("a signer without a key accepts its own tokens")
	}
}

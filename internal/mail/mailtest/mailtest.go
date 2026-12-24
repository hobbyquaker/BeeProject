// Package mailtest is a mail server for tests: it runs in the process, listens on the loopback
// interface, keeps what it is given and delivers nothing anywhere.
package mailtest

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"fmt"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Options make the server misbehave or ask for more.
type Options struct {
	// TLS: with Implicit the server speaks TLS from the first byte, otherwise it offers STARTTLS.
	TLS      *tls.Config
	Implicit bool
	// Username and Password: AUTH PLAIN is required and must match.
	Username, Password string
}

// Message is a mail the server took.
type Message struct {
	From string
	To   []string
	Data []byte
	TLS  bool // it came over an encrypted connection
	Auth bool // the client signed in
}

// Server is a running test server.
type Server struct {
	Host string
	Port int

	opts Options
	ln   net.Listener

	mu       sync.Mutex
	messages []Message
	rcptCode int  // answer RCPT with this code (0: accept)
	dataCode int  // answer the end of DATA with this code (0: accept)
	silent   bool // accept connections and say nothing
	conns    int
}

// Start runs a server until the test ends.
func Start(t testing.TB, opts Options) *Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, opts: opts, ln: ln}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

// Messages returns what the server has taken so far.
func (s *Server) Messages() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Message(nil), s.messages...)
}

// Take returns the messages and forgets them.
func (s *Server) Take() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.messages
	s.messages = nil
	return out
}

// Connections is how many connections the server has seen.
func (s *Server) Connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conns
}

// RefuseRecipients makes the server answer RCPT TO with the code (550: for good, 450: for now);
// 0 accepts again.
func (s *Server) RefuseRecipients(code int) { s.mu.Lock(); s.rcptCode = code; s.mu.Unlock() }

// RefuseData makes the server refuse the message after DATA with the code; 0 accepts again.
func (s *Server) RefuseData(code int) { s.mu.Lock(); s.dataCode = code; s.mu.Unlock() }

// Silent makes the server accept connections without ever saying a word (true) or behave (false).
func (s *Server) Silent(on bool) { s.mu.Lock(); s.silent = on; s.mu.Unlock() }

// Close stops the server: connections are refused from now on.
func (s *Server) Close() { s.ln.Close() }

func (s *Server) serve(conn net.Conn) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(30 * time.Second)) //nolint:errcheck
	s.mu.Lock()
	s.conns++
	silent := s.silent
	s.mu.Unlock()
	if silent {
		io.Copy(io.Discard, conn) //nolint:errcheck // until the client gives up
		return
	}
	encrypted := false
	if s.opts.TLS != nil && s.opts.Implicit {
		tc := tls.Server(conn, s.opts.TLS)
		if tc.Handshake() != nil {
			return
		}
		conn, encrypted = tc, true
	}
	r := bufio.NewReader(conn)
	say := func(format string, args ...any) { fmt.Fprintf(conn, format+"\r\n", args...) }
	say("220 mailtest ESMTP")
	var msg Message
	authed := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb, arg, _ := strings.Cut(line, " ")
		switch strings.ToUpper(verb) {
		case "EHLO", "HELO":
			say("250-mailtest")
			if s.opts.TLS != nil && !encrypted {
				say("250-STARTTLS")
			}
			if s.opts.Username != "" {
				say("250-AUTH PLAIN")
			}
			say("250 8BITMIME")
		case "STARTTLS":
			if s.opts.TLS == nil || encrypted {
				say("502 not available")
				continue
			}
			say("220 go ahead")
			tc := tls.Server(conn, s.opts.TLS)
			if tc.Handshake() != nil {
				return
			}
			conn, encrypted = tc, true
			r = bufio.NewReader(conn)
		case "AUTH":
			mech, initial, _ := strings.Cut(arg, " ")
			raw, _ := base64.StdEncoding.DecodeString(initial)
			parts := strings.Split(string(raw), "\x00")
			if strings.ToUpper(mech) == "PLAIN" && len(parts) == 3 && parts[1] == s.opts.Username && parts[2] == s.opts.Password && s.opts.Username != "" {
				authed = true
				say("235 welcome")
			} else {
				say("535 authentication failed")
			}
		case "MAIL":
			if s.opts.Username != "" && !authed {
				say("530 authentication required")
				continue
			}
			msg = Message{From: address(arg), TLS: encrypted, Auth: authed}
			say("250 ok")
		case "RCPT":
			s.mu.Lock()
			code := s.rcptCode
			s.mu.Unlock()
			if code != 0 {
				say("%d recipient refused", code)
				continue
			}
			msg.To = append(msg.To, address(arg))
			say("250 ok")
		case "DATA":
			say("354 go ahead")
			var data bytes.Buffer
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				data.WriteString(strings.TrimPrefix(l, "."))
			}
			s.mu.Lock()
			code := s.dataCode
			if code == 0 {
				msg.Data = data.Bytes()
				s.messages = append(s.messages, msg)
			}
			s.mu.Unlock()
			if code != 0 {
				say("%d message refused", code)
				continue
			}
			say("250 queued")
		case "RSET", "NOOP":
			say("250 ok")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("500 what?")
		}
	}
}

// address takes the address out of "FROM:<a@b> BODY=8BITMIME".
func address(arg string) string {
	i, j := strings.IndexByte(arg, '<'), strings.IndexByte(arg, '>')
	if i < 0 || j < i {
		return arg
	}
	return arg[i+1 : j]
}

// Parsed is a message taken apart.
type Parsed struct {
	Header  netmail.Header
	Subject string // decoded
	Text    string
	HTML    string
}

// Parse takes a multipart/alternative message apart and fails the test if it is not one.
func (m Message) Parse(t testing.TB) Parsed {
	t.Helper()
	msg, err := netmail.ReadMessage(bytes.NewReader(m.Data))
	if err != nil {
		t.Fatalf("mailtest: not a message: %v\n%s", err, m.Data)
	}
	p := Parsed{Header: msg.Header}
	if p.Subject, err = new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject")); err != nil {
		t.Fatalf("mailtest: subject: %v", err)
	}
	mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/alternative" {
		t.Fatalf("mailtest: content type %q: %v", msg.Header.Get("Content-Type"), err)
	}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("mailtest: part: %v", err)
		}
		// multipart.Reader decodes quoted-printable itself and removes the header.
		var body []byte
		if part.Header.Get("Content-Transfer-Encoding") != "" {
			body, err = io.ReadAll(quotedprintable.NewReader(part))
		} else {
			body, err = io.ReadAll(part)
		}
		if err != nil {
			t.Fatalf("mailtest: body: %v", err)
		}
		text := strings.ReplaceAll(string(body), "\r\n", "\n")
		switch kind, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type")); kind {
		case "text/plain":
			p.Text = text
		case "text/html":
			p.HTML = text
		}
	}
	if p.Text == "" || p.HTML == "" {
		t.Fatalf("mailtest: a part is missing:\n%s", m.Data)
	}
	return p
}

// Certificate makes a certificate for 127.0.0.1 and the two sides' configurations: the server's,
// and one for a client that trusts exactly this certificate.
func Certificate(t testing.TB) (server, client *tls.Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "mailtest"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	server = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	client = &tls.Config{RootCAs: pool, ServerName: "127.0.0.1"}
	return server, client
}

// Addr is host:port.
func (s *Server) Addr() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

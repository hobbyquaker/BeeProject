// Package mail sends BeeProject's e-mails: the bundles of notifications and the summaries (roadmap
// item 66; docs/api.md, Watching, e-mail and the summary).
//
//   - smtp.go: the SMTP client. message.go: building a message. token.go: the signed unsubscribe links.
//   - bundle.go, digest.go, words.go, templates/: what the mails say, in German and English.
//   - service.go: the queue's clockwork: closing windows, deciding summaries, delivering.
package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"time"
)

// Sender delivers one finished message. from and to are bare addresses for the envelope.
type Sender interface {
	Send(ctx context.Context, from, to string, message []byte) error
}

// SendError is a failed delivery. Its text never contains the password.
type SendError struct {
	// Stage is where it failed: connect, tls, auth, or the SMTP command.
	Stage string
	// Permanent: the server refused the message for good (a 5xx answer to the envelope or the
	// data); trying again would not help.
	Permanent bool
	Err       error
}

func (e *SendError) Error() string { return "smtp " + e.Stage + ": " + e.Err.Error() }
func (e *SendError) Unwrap() error { return e.Err }

// The ways to secure the connection.
const (
	TLSAuto     = ""         // STARTTLS if the server offers it
	TLSNone     = "none"     // never
	TLSStartTLS = "starttls" // STARTTLS, or no mail
	TLSImplicit = "tls"      // TLS from the first byte (port 465)
)

// SMTP is a Sender that speaks to one mail server, a new connection per message.
type SMTP struct {
	Host     string
	Port     int
	Username string // empty: no authentication
	Password string
	TLS      string
	// HelloName is what the client calls itself (EHLO); "localhost" if empty.
	HelloName string
	// Timeout covers a whole delivery; 30 seconds if zero.
	Timeout time.Duration
	// TLSConfig replaces the default (the system's trusted roots, the host's name); for tests.
	TLSConfig *tls.Config
}

func (c *SMTP) tlsConfig() *tls.Config {
	if c.TLSConfig != nil {
		return c.TLSConfig
	}
	return &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}
}

// Send implements Sender.
func (c *SMTP) Send(ctx context.Context, from, to string, message []byte) error {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	deadline, _ := ctx.Deadline()

	fail := func(stage string, err error) error {
		var tp *textproto.Error
		return &SendError{Stage: stage, Permanent: errors.As(err, &tp) && tp.Code >= 500 && tp.Code < 600, Err: err}
	}

	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return &SendError{Stage: "connect", Err: err}
	}
	defer conn.Close()
	// One deadline for everything: a server that stops answering cannot hold the queue up.
	if err := conn.SetDeadline(deadline); err != nil {
		return &SendError{Stage: "connect", Err: err}
	}
	// And a cancelled context (shutdown) ends it at once.
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	encrypted := false
	if c.TLS == TLSImplicit {
		tc := tls.Client(conn, c.tlsConfig())
		if err := tc.HandshakeContext(ctx); err != nil {
			return &SendError{Stage: "tls", Err: err}
		}
		conn, encrypted = tc, true
	}
	client, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return &SendError{Stage: "connect", Err: err} // also a 554 greeting: try again later
	}
	defer client.Close()
	hello := c.HelloName
	if hello == "" {
		hello = "localhost"
	}
	if err := client.Hello(hello); err != nil {
		return &SendError{Stage: "hello", Err: err}
	}
	if c.TLS == TLSAuto || c.TLS == TLSStartTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			// Offered and failing (a certificate that cannot be verified) is an error, never a
			// reason to go on in the clear.
			if err := client.StartTLS(c.tlsConfig()); err != nil {
				return &SendError{Stage: "tls", Err: err}
			}
			encrypted = true
		} else if c.TLS == TLSStartTLS {
			return &SendError{Stage: "tls", Err: errors.New("the server does not offer STARTTLS")}
		}
	}
	if c.Username != "" {
		if !encrypted {
			return &SendError{Stage: "auth", Err: errors.New("refusing to send the password over an unencrypted connection")}
		}
		if err := client.Auth(plainAuth{c.Username, c.Password}); err != nil {
			// The server's answer, never ours: the password is not in it.
			return &SendError{Stage: "auth", Err: fmt.Errorf("the server refused the sign-in: %w", err)}
		}
	}
	if err := client.Mail(from); err != nil {
		return fail("mail from", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fail("rcpt to", err)
	}
	w, err := client.Data()
	if err != nil {
		return fail("data", err)
	}
	if _, err := w.Write(message); err != nil {
		return &SendError{Stage: "data", Err: err}
	}
	if err := w.Close(); err != nil {
		return fail("data", err)
	}
	// The message is accepted; a failing QUIT changes nothing about that.
	client.Quit() //nolint:errcheck
	return nil
}

// plainAuth is AUTH PLAIN. Send has made sure the connection is encrypted (net/smtp's own
// PlainAuth would refuse an implicit TLS connection it cannot see).
type plainAuth struct{ username, password string }

func (a plainAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}

func (a plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected challenge from the server")
	}
	return nil, nil
}

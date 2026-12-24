package mail

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/mail/mailtest"
)

const testMessage = "Subject: hi\r\n\r\nline\r\n.leading dot\r\n"

func client(srv *mailtest.Server) *SMTP {
	return &SMTP{Host: srv.Host, Port: srv.Port, Timeout: 5 * time.Second}
}

func sendErr(t *testing.T, c *SMTP) *SendError {
	t.Helper()
	err := c.Send(context.Background(), "bee@example.test", "olga@example.test", []byte(testMessage))
	var se *SendError
	if !errors.As(err, &se) {
		t.Fatalf("error = %v, want a SendError", err)
	}
	return se
}

func TestSMTPPlain(t *testing.T) {
	srv := mailtest.Start(t, mailtest.Options{})
	if err := client(srv).Send(context.Background(), "bee@example.test", "olga@example.test", []byte(testMessage)); err != nil {
		t.Fatal(err)
	}
	got := srv.Messages()
	if len(got) != 1 || got[0].From != "bee@example.test" || len(got[0].To) != 1 || got[0].To[0] != "olga@example.test" ||
		string(got[0].Data) != testMessage || got[0].TLS {
		t.Errorf("got %+v", got)
	}
}

func TestSMTPTLS(t *testing.T) {
	serverTLS, clientTLS := mailtest.Certificate(t)
	t.Run("starttls is used when offered", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{TLS: serverTLS})
		c := client(srv)
		c.TLSConfig = clientTLS
		if err := c.Send(context.Background(), "a@example.test", "b@example.test", []byte(testMessage)); err != nil {
			t.Fatal(err)
		}
		if got := srv.Messages(); len(got) != 1 || !got[0].TLS {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("a certificate that is not trusted is an error, not a reason to go on in the clear", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{TLS: serverTLS})
		c := client(srv) // the system's roots do not know the test certificate
		if se := sendErr(t, c); se.Stage != "tls" || se.Permanent {
			t.Errorf("error %+v", se)
		}
		if len(srv.Messages()) != 0 {
			t.Error("the message went out")
		}
	})
	t.Run("starttls required but not offered", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{})
		c := client(srv)
		c.TLS = TLSStartTLS
		if se := sendErr(t, c); se.Stage != "tls" {
			t.Errorf("error %+v", se)
		}
		if len(srv.Messages()) != 0 {
			t.Error("the message went out")
		}
	})
	t.Run("none ignores the offer", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{TLS: serverTLS})
		c := client(srv)
		c.TLS = TLSNone
		if err := c.Send(context.Background(), "a@example.test", "b@example.test", []byte(testMessage)); err != nil {
			t.Fatal(err)
		}
		if got := srv.Messages(); len(got) != 1 || got[0].TLS {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("implicit", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{TLS: serverTLS, Implicit: true, Username: "bee", Password: "s3cret"})
		c := client(srv)
		c.TLS, c.TLSConfig, c.Username, c.Password = TLSImplicit, clientTLS, "bee", "s3cret"
		if err := c.Send(context.Background(), "a@example.test", "b@example.test", []byte(testMessage)); err != nil {
			t.Fatal(err)
		}
		if got := srv.Messages(); len(got) != 1 || !got[0].TLS || !got[0].Auth {
			t.Errorf("got %+v", got)
		}
	})
}

func TestSMTPAuth(t *testing.T) {
	serverTLS, clientTLS := mailtest.Certificate(t)
	t.Run("signs in over starttls", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{TLS: serverTLS, Username: "bee", Password: "s3cret"})
		c := client(srv)
		c.TLSConfig, c.Username, c.Password = clientTLS, "bee", "s3cret"
		if err := c.Send(context.Background(), "a@example.test", "b@example.test", []byte(testMessage)); err != nil {
			t.Fatal(err)
		}
		if got := srv.Messages(); len(got) != 1 || !got[0].Auth {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("a wrong password fails without showing it", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{TLS: serverTLS, Username: "bee", Password: "s3cret"})
		c := client(srv)
		c.TLSConfig, c.Username, c.Password = clientTLS, "bee", "hunter2-wrong"
		se := sendErr(t, c)
		if se.Stage != "auth" || strings.Contains(se.Error(), "hunter2") {
			t.Errorf("error %v", se)
		}
	})
	t.Run("never over an unencrypted connection", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{Username: "bee", Password: "s3cret"})
		c := client(srv)
		c.Username, c.Password = "bee", "s3cret"
		se := sendErr(t, c)
		if se.Stage != "auth" || !strings.Contains(se.Error(), "unencrypted") || strings.Contains(se.Error(), "s3cret") {
			t.Errorf("error %v", se)
		}
	})
}

func TestSMTPFailures(t *testing.T) {
	t.Run("a refused recipient is for good", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{})
		srv.RefuseRecipients(550)
		if se := sendErr(t, client(srv)); !se.Permanent || se.Stage != "rcpt to" {
			t.Errorf("error %+v", se)
		}
	})
	t.Run("a busy server is not", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{})
		srv.RefuseData(451)
		if se := sendErr(t, client(srv)); se.Permanent || se.Stage != "data" {
			t.Errorf("error %+v", se)
		}
	})
	t.Run("a server that says nothing costs the timeout and no more", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{})
		srv.Silent(true)
		c := client(srv)
		c.Timeout = 200 * time.Millisecond
		start := time.Now()
		if se := sendErr(t, c); se.Permanent {
			t.Errorf("error %+v", se)
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("took %v", d)
		}
	})
	t.Run("nobody listening", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		ln.Close()
		if se := sendErr(t, &SMTP{Host: "127.0.0.1", Port: port, Timeout: time.Second}); se.Stage != "connect" || se.Permanent {
			t.Errorf("error %+v", se)
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		srv := mailtest.Start(t, mailtest.Options{})
		srv.Silent(true)
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(50*time.Millisecond, cancel)
		start := time.Now()
		if err := client(srv).Send(ctx, "a@example.test", "b@example.test", []byte(testMessage)); err == nil {
			t.Error("no error")
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("took %v", d)
		}
	})
}

package wiki

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func runGit(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// gitServer serves a new bare repository over http, the way a forge does. It wants the token.
func gitServer(t *testing.T, token string) (url, repo string) {
	t.Helper()
	root := t.TempDir()
	repo = filepath.Join(root, "wiki.git")
	runGit(t, "init", "-q", "--bare", "-b", "main", repo)
	runGit(t, "-C", repo, "config", "http.receivepack", "true")
	backend := &cgi.Handler{Path: filepath.Join(runGit(t, "--exec-path"), "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, password, _ := r.BasicAuth(); password != token {
			w.Header().Set("WWW-Authenticate", "Basic")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/wiki.git", repo
}

func (f *fixture) mirrorTo(remote Remote) *Mirror {
	f.T.Helper()
	f.must(f.ready(f.ctx))
	m := newMirror(f.dir, remote, slog.New(slog.NewTextHandler(io.Discard, nil)))
	m.delay, m.retry = 5*time.Millisecond, 5*time.Millisecond
	f.mirror = m
	return m
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 1000 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

func TestMirrorOverHTTP(t *testing.T) {
	f := newFixture(t)
	if st := f.Mirror(); st.Enabled || st.Remote != nil {
		t.Errorf("without a remote: %+v", st)
	}
	url, repo := gitServer(t, "s3cret")
	m := f.mirrorTo(Remote{URL: url, Token: "s3cret"})
	ctx, cancel := context.WithCancel(f.ctx)
	defer cancel()
	go m.run(ctx)
	synced := func() bool {
		st := f.Mirror()
		return !st.Pending && st.LastError == nil && st.LastPushAt != nil &&
			runGit(t, "-C", repo, "rev-list", "--all", "-1") == runGit(t, "-C", f.dir, "rev-parse", "HEAD")
	}
	waitFor(t, "the first push", synced)
	f.create("", "Haus", "Text")
	f.create("haus", "Dach", "Text")
	waitFor(t, "the push after a change", synced)
	if got := runGit(t, "-C", repo, "show", "main:haus/dach.md"); got != "# Dach\n\nText" {
		t.Errorf("the remote has %q", got)
	}
	if st := f.Mirror(); strings.Contains(*st.Remote, "s3cret") || !strings.HasSuffix(*st.Remote, "/wiki") {
		t.Errorf("remote %q", *st.Remote)
	}

	// The remote goes away and comes back: saving goes on, the push is made up for.
	f.must(os.Rename(repo, repo+".away"))
	f.create("", "Garten", "")
	waitFor(t, "an error", func() bool { st := f.Mirror(); return st.LastError != nil && st.Pending })
	f.must(os.Rename(repo+".away", repo))
	waitFor(t, "the retry", synced)
}

func TestMirrorErrors(t *testing.T) {
	f := newFixture(t)
	url, repo := gitServer(t, "right")
	if err := f.mirrorTo(Remote{URL: url, Token: "wrong"}).push(f.ctx); err == nil || !strings.Contains(err.Error(), "credentials") || strings.Contains(err.Error(), "wrong") {
		t.Errorf("wrong token: %v", err)
	}
	// Someone else's content must survive, whether or not it shares our history.
	other := newFixture(t)
	other.create("", "Wertvoll", "")
	other.must(other.mirrorTo(Remote{URL: url, Token: "right"}).push(f.ctx))
	head := runGit(t, "-C", repo, "rev-parse", "main")
	m := f.mirrorTo(Remote{URL: url, Token: "right"})
	if err := m.push(f.ctx); err == nil || !strings.Contains(err.Error(), "nothing was overwritten") {
		t.Errorf("foreign history: %v", err)
	}
	if runGit(t, "-C", repo, "rev-parse", "main") != head {
		t.Error("the remote was overwritten")
	}

	// The way back from the backup: a bare clone in place of the data.
	restored := newFixture(t)
	runGit(t, "clone", "-q", "--bare", repo, restored.dir)
	restored.wantOutline("willkommen wertvoll")
	restored.create("", "Weiter", "")
	restored.must(restored.mirrorTo(Remote{URL: url, Token: "right"}).push(f.ctx))
}

func TestMirrorOverSSH(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	repo := filepath.Join(dir, "wiki.git")
	runGit(t, "init", "-q", "--bare", "-b", "main", repo)
	_, clientKey, err := ed25519.GenerateKey(rand.Reader)
	f.must(err)
	block, err := ssh.MarshalPrivateKey(clientKey, "")
	f.must(err)
	keyFile := filepath.Join(dir, "key")
	f.must(os.WriteFile(keyFile, pem.EncodeToMemory(block), 0o600))
	clientSigner, err := ssh.NewSignerFromKey(clientKey)
	f.must(err)

	newHostKey := func() ssh.Signer {
		_, k, err := ed25519.GenerateKey(rand.Reader)
		f.must(err)
		s, err := ssh.NewSignerFromKey(k)
		f.must(err)
		return s
	}
	var hostKey atomic.Value // ssh.Signer
	hostKey.Store(newHostKey())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	f.must(err)
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			cfg := &ssh.ServerConfig{PublicKeyCallback: func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
				if c.User() != "git" || string(key.Marshal()) != string(clientSigner.PublicKey().Marshal()) {
					return nil, io.ErrUnexpectedEOF
				}
				return nil, nil
			}}
			cfg.AddHostKey(hostKey.Load().(ssh.Signer))
			go serveSSH(conn, cfg)
		}
	}()

	remote := Remote{URL: "ssh://git@" + ln.Addr().String() + repo, SSHKey: keyFile, KnownHosts: filepath.Join(dir, "known_hosts")}
	m := f.mirrorTo(remote)
	f.must(m.push(f.ctx))
	if runGit(t, "-C", repo, "rev-parse", "main") != runGit(t, "-C", f.dir, "rev-parse", "HEAD") {
		t.Error("not pushed")
	}
	f.create("", "Haus", "")
	f.must(m.push(f.ctx)) // the host is known now

	hostKey.Store(newHostKey())
	f.create("", "Hof", "")
	if err := m.push(f.ctx); err == nil || !strings.Contains(err.Error(), "host key") {
		t.Errorf("another host key: %v", err)
	}
}

// serveSSH runs git-receive-pack for one connection.
func serveSSH(conn net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		ch, reqs, err := nc.Accept()
		if err != nil {
			return
		}
		for req := range reqs {
			if req.Type != "exec" {
				req.Reply(false, nil)
				continue
			}
			req.Reply(true, nil)
			var payload struct{ Command string }
			ssh.Unmarshal(req.Payload, &payload)
			cmd := exec.Command("sh", "-c", payload.Command)
			stdin, _ := cmd.StdinPipe()
			cmd.Stdout, cmd.Stderr = ch, ch.Stderr()
			go func() { io.Copy(stdin, ch); stdin.Close() }()
			status := struct{ Code uint32 }{}
			if cmd.Run() != nil {
				status.Code = 1
			}
			ch.SendRequest("exit-status", false, ssh.Marshal(status))
			ch.Close()
		}
	}
}

func TestRemoteName(t *testing.T) {
	for raw, want := range map[string]string{
		"https://user:pw@git.example.org/bee/wiki.git": "git.example.org/bee/wiki",
		"ssh://git@git.example.org:2222/bee/wiki.git":  "git.example.org:2222/bee/wiki",
		"git@git.example.org:bee/wiki.git":             "git.example.org/bee/wiki",
	} {
		if got := remoteName(raw); got != want {
			t.Errorf("remoteName(%q) = %q", raw, got)
		}
	}
}

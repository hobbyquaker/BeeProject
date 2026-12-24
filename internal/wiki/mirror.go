package wiki

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Remote is where the repository is mirrored to. An empty URL means nowhere.
type Remote struct {
	URL    string
	Token  string // for https
	SSHKey string // path of a private key without a passphrase, for ssh
	// KnownHosts is the file with the ssh host keys. The key of a host that is not in it is
	// added at the first contact; from then on the host has to show that key.
	KnownHosts string
}

// MirrorStatus is what the application shows about the mirror.
type MirrorStatus struct {
	Enabled    bool        `json:"enabled"`
	Remote     *string     `json:"remote"` // host/path, without credentials
	LastPushAt *store.Time `json:"last_push_at"`
	LastError  *string     `json:"last_error"`
	Pending    bool        `json:"pending"`
}

// Mirror pushes the branch to the remote a little after each change. It never pulls and never
// forces: a remote with other content is an error to be looked at, not something to overwrite.
// (Think of a server set up anew: its empty wiki must not replace the backup.)
type Mirror struct {
	dir    string
	remote Remote
	log    *slog.Logger
	wake   chan struct{}

	delay    time.Duration // from a change to the push, to combine several
	retry    time.Duration // after a failure; doubles up to maxRetry
	maxRetry time.Duration
	timeout  time.Duration

	mu     sync.Mutex
	status MirrorStatus
}

func newMirror(dir string, remote Remote, log *slog.Logger) *Mirror {
	m := &Mirror{dir: dir, remote: remote, log: log, wake: make(chan struct{}, 1),
		delay: 10 * time.Second, retry: 30 * time.Second, maxRetry: 30 * time.Minute, timeout: 10 * time.Minute}
	if remote.URL != "" {
		name := remoteName(remote.URL)
		m.status = MirrorStatus{Enabled: true, Remote: &name, Pending: true}
	}
	return m
}

// Status returns the current state.
func (m *Mirror) Status() MirrorStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// changed asks for a push. It never waits.
func (m *Mirror) changed() {
	if m.remote.URL == "" {
		return
	}
	m.mu.Lock()
	m.status.Pending = true
	m.mu.Unlock()
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// run pushes once at the start and after every change until ctx is cancelled.
func (m *Mirror) run(ctx context.Context) {
	if m.remote.URL == "" {
		return
	}
	wait := time.Duration(0)
	retry := m.retry
	for {
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		m.mu.Lock()
		m.status.Pending = false // a change from here on sets it again
		m.mu.Unlock()
		err := m.push(ctx)
		if ctx.Err() != nil {
			return
		}
		m.mu.Lock()
		if err != nil {
			text := err.Error()
			m.status.LastError, m.status.Pending = &text, true
		} else {
			now := store.Now()
			m.status.LastPushAt, m.status.LastError = &now, nil
		}
		m.mu.Unlock()
		if err != nil {
			m.log.Warn("cannot mirror the wiki", "remote", *m.status.Remote, "err", err, "retry_in", retry)
			wait, retry = retry, min(2*retry, m.maxRetry)
			continue
		}
		retry = m.retry
		select {
		case <-ctx.Done():
			return
		case <-m.wake:
			wait = m.delay
		}
	}
}

// push sends the branch to the remote. The error is fit to be shown.
func (m *Mirror) push(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	// A handle of its own: a slow push must not hold up the wiki.
	r, err := openExisting(m.dir)
	if err != nil {
		return err
	}
	auth, err := m.auth()
	if err != nil {
		return err
	}
	address := m.remote.URL
	if u, err := url.Parse(address); err == nil && u.User != nil && u.Scheme != "ssh" {
		u.User = nil // it is in auth
		address = u.String()
	}
	remote := git.NewRemote(r.git.Storer, &config.RemoteConfig{Name: "mirror", URLs: []string{address}})
	err = remote.PushContext(ctx, &git.PushOptions{
		RemoteName: "mirror",
		RefSpecs:   []config.RefSpec{config.RefSpec(r.branch + ":" + r.branch)},
		Auth:       auth,
	})
	switch {
	case err == nil, errors.Is(err, git.NoErrAlreadyUpToDate):
		return nil
	case errors.Is(err, git.ErrForceNeeded), errors.Is(err, plumbing.ErrObjectNotFound),
		strings.Contains(err.Error(), "non-fast-forward"):
		return errors.New("the remote has commits that this wiki does not have; nothing was overwritten. " +
			"The mirror needs an empty repository, or one that only this wiki pushes to")
	case errors.Is(err, transport.ErrAuthenticationRequired), errors.Is(err, transport.ErrAuthorizationFailed):
		return errors.New("the remote rejected the credentials")
	case errors.Is(err, transport.ErrRepositoryNotFound):
		return errors.New("the remote repository does not exist, or the credentials do not give access to it")
	}
	text := err.Error()
	if m.remote.Token != "" {
		text = strings.ReplaceAll(text, m.remote.Token, "***")
	}
	return errors.New(text)
}

// auth builds the credentials for the remote, nil if there are none.
func (m *Mirror) auth() (transport.AuthMethod, error) {
	ep, err := transport.NewEndpoint(m.remote.URL)
	if err != nil {
		return nil, errors.New("the address of the remote is not valid")
	}
	switch ep.Protocol {
	case "http", "https":
		user, password := ep.User, ep.Password
		if m.remote.Token != "" {
			password = m.remote.Token
			if user == "" {
				user = "beeproject" // forges look at the token only, but want a name
			}
		}
		if user == "" && password == "" {
			return nil, nil
		}
		return &githttp.BasicAuth{Username: user, Password: password}, nil
	case "ssh":
		if m.remote.SSHKey == "" {
			return nil, errors.New("BEE_WIKI_REMOTE_SSH_KEY is needed for an ssh remote")
		}
		pem, err := os.ReadFile(m.remote.SSHKey)
		if err != nil {
			return nil, fmt.Errorf("cannot read the ssh key: %w", err)
		}
		signer, err := ssh.ParsePrivateKey(pem)
		if err != nil {
			return nil, fmt.Errorf("cannot use the ssh key: %w", err)
		}
		user := ep.User
		if user == "" {
			user = "git"
		}
		return &sshAuth{user: user, signer: signer, hosts: m.remote.KnownHosts, addr: hostPort(ep)}, nil
	}
	return nil, nil
}

func hostPort(ep *transport.Endpoint) string {
	port := ep.Port
	if port <= 0 {
		port = 22
	}
	return net.JoinHostPort(ep.Host, fmt.Sprint(port))
}

// sshAuth authenticates with a key and checks the host against a file of known hosts,
// trusting a new host at the first contact.
type sshAuth struct {
	user   string
	signer ssh.Signer
	hosts  string
	addr   string
}

var _ gitssh.AuthMethod = (*sshAuth)(nil)

func (a *sshAuth) Name() string   { return "ssh-key" }
func (a *sshAuth) String() string { return "ssh key of " + a.user }

// ClientConfig implements the ssh transport's AuthMethod.
func (a *sshAuth) ClientConfig() (*ssh.ClientConfig, error) {
	f, err := os.OpenFile(a.hosts, os.O_CREATE|os.O_RDONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot read the known hosts: %w", err)
	}
	f.Close()
	check, err := knownhosts.New(a.hosts)
	if err != nil {
		return nil, fmt.Errorf("cannot read the known hosts: %w", err)
	}
	return &ssh.ClientConfig{
		User:              a.user,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(a.signer)},
		HostKeyAlgorithms: a.knownAlgorithms(check),
		Timeout:           30 * time.Second,
		HostKeyCallback: func(host string, addr net.Addr, key ssh.PublicKey) error {
			err := check(host, addr, key)
			var ke *knownhosts.KeyError
			if errors.As(err, &ke) {
				if len(ke.Want) == 0 {
					return a.remember(host, key)
				}
				return fmt.Errorf("the ssh host key of %s is not the one in %s", host, a.hosts)
			}
			return err
		},
	}, nil
}

func (a *sshAuth) remember(host string, key ssh.PublicKey) error {
	f, err := os.OpenFile(a.hosts, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, knownhosts.Line([]string{knownhosts.Normalize(host)}, key))
	return errors.Join(err, f.Close())
}

// knownAlgorithms asks the host for a kind of key that is on file for it; nil for a new host.
func (a *sshAuth) knownAlgorithms(check ssh.HostKeyCallback) []string {
	err := check(a.addr, &net.TCPAddr{IP: net.IPv4zero}, unknownKey{})
	var ke *knownhosts.KeyError
	if !errors.As(err, &ke) {
		return nil
	}
	var list []string
	for _, k := range ke.Want {
		if t := k.Key.Type(); t == ssh.KeyAlgoRSA {
			list = append(list, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, t)
		} else {
			list = append(list, t)
		}
	}
	return list
}

// unknownKey is a key no host has, to look up what is on file.
type unknownKey struct{}

func (unknownKey) Type() string                        { return "none" }
func (unknownKey) Marshal() []byte                     { return []byte("none") }
func (unknownKey) Verify([]byte, *ssh.Signature) error { return fs.ErrInvalid }

// remoteName is the address without scheme and credentials.
func remoteName(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Host + strings.TrimSuffix(u.Path, ".git")
	}
	if _, rest, ok := strings.Cut(raw, "@"); ok {
		raw = rest
	}
	return strings.TrimSuffix(strings.Replace(raw, ":", "/", 1), ".git")
}

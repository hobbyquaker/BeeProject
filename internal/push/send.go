package push

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/store"
)

// The push services of the browsers. The address a message is sent to comes from the client, so
// nothing but these is ever called: otherwise anybody with an account could make the server send
// requests into the household's network. "*." stands for any subdomain.
var services = []string{
	"*.push.apple.com",                  // Safari, and every browser on iPhone and iPad
	"fcm.googleapis.com",                // Chrome, Brave, Samsung Internet, Opera, Vivaldi
	"jmt17.google.com",                  // Chrome, some versions
	"updates.push.services.mozilla.com", // Firefox
	"*.notify.windows.com",              // Edge
}

// maxEndpoint is how long an address may be. Those in use have 200 to 600 characters.
const maxEndpoint = 2048

func knownService(host string) bool {
	host = strings.ToLower(host)
	for _, s := range services {
		if suffix, wild := strings.CutPrefix(s, "*"); (wild && strings.HasSuffix(host, suffix) && len(host) > len(suffix)) || host == s {
			return true
		}
	}
	return false
}

// checkEndpoint parses an address and refuses what is not one of a push service. devOrigin, for
// tests, is one more origin that is allowed.
func checkEndpoint(raw, devOrigin string) (*url.URL, error) {
	if len(raw) > maxEndpoint {
		return nil, errors.New("the address is too long")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Opaque != "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("this is not the address of a push service")
	}
	if devOrigin != "" && originOf(u) == devOrigin {
		return u, nil
	}
	if u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") || !knownService(u.Hostname()) {
		return nil, errors.New("this is not the address of a push service that BeeProject knows")
	}
	return u, nil
}

func originOf(u *url.URL) string { return u.Scheme + "://" + u.Host }

// publicOnly refuses connections to addresses that are not on the internet, whatever the name of a
// push service resolves to.
func publicOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if !isPublic(ap.Addr()) {
		return errors.New("the push service's name leads to an address that is not on the internet")
	}
	return nil
}

var notPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT, also Tailscale
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
}

func isPublic(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// Error is why a message did not go out. Its text names neither the address of the device nor a key.
type Error struct {
	Status     int           // of the push service's answer, 0 without one
	Gone       bool          // the device does not exist any more
	Permanent  bool          // trying again would not help
	RetryAfter time.Duration // what the push service asks for, 0 for nothing
	Text       string
}

func (e *Error) Error() string { return e.Text }

// Sender delivers one encrypted message.
type Sender struct {
	direct, proxied, dev *http.Client
	devOrigin            string
}

const timeout = 10 * time.Second

func newSender(devOrigin string) *Sender {
	client := func(control func(string, string, syscall.RawConn) error, proxy func(*http.Request) (*url.URL, error)) *http.Client {
		dialer := &net.Dialer{Timeout: 5 * time.Second, Control: control}
		return &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{Proxy: proxy, DialContext: dialer.DialContext, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 5 * time.Second,
				MaxIdleConns: 8, IdleConnTimeout: time.Minute, MaxResponseHeaderBytes: 64 << 10},
			// A push service has no reason to send us somewhere else.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &Sender{
		direct: client(publicOnly, nil),
		// Through the proxy of HTTPS_PROXY, which may well be in the local network; it is the admin's, and
		// it resolves the name.
		proxied:   client(nil, http.ProxyFromEnvironment),
		dev:       client(nil, nil),
		devOrigin: devOrigin,
	}
}

func (s *Sender) clientFor(u *url.URL) *http.Client {
	if s.devOrigin != "" && originOf(u) == s.devOrigin {
		return s.dev
	}
	if p, err := http.ProxyFromEnvironment(&http.Request{URL: u}); err != nil || p != nil {
		return s.proxied
	}
	return s.direct
}

// Send encrypts the message for the device and gives it to its push service. An error is an *Error.
func (s *Sender) Send(ctx context.Context, id *Identity, to store.PushSubscription, payload []byte, now time.Time) error {
	u, err := checkEndpoint(to.Endpoint, s.devOrigin) // again: the list may have changed since
	if err != nil {
		return &Error{Permanent: true, Text: err.Error()}
	}
	body, err := Encrypt(payload, to.P256dh, to.Auth)
	if err != nil {
		return &Error{Permanent: true, Text: err.Error()}
	}
	auth, err := id.Authorization(originOf(u), now)
	if err != nil {
		return &Error{Permanent: true, Text: err.Error()}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return &Error{Permanent: true, Text: "the address cannot be used"}
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(lifetime/time.Second)))
	// Everything sent is shown at once and meant for one person; "normal" may wait while a phone sleeps.
	req.Header.Set("Urgency", "high")
	resp, err := s.clientFor(u).Do(req)
	if err != nil {
		var ue *url.Error // its text has the address of the device in it
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return &Error{Text: fmt.Sprintf("%s cannot be reached: %v", u.Host, err)}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	reason, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	e := &Error{Status: resp.StatusCode, Text: fmt.Sprintf("%s answered %d %q", u.Host, resp.StatusCode, reason)}
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		e.Gone, e.Permanent = true, true
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		if n, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && n > 0 {
			e.RetryAfter = min(time.Duration(n)*time.Second, lifetime)
		}
	default:
		e.Permanent = true
	}
	return e
}

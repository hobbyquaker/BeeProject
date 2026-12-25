// Package pushtest is a push service for tests: it runs in the test, checks requests the way the
// real ones do, and decrypts what arrives with the keys of the device it is for.
package pushtest

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/push"
)

var b64 = base64.RawURLEncoding

// Message is what a device showed.
type Message struct {
	WebPush      int `json:"web_push"`
	Notification struct {
		Title    string `json:"title"`
		Body     string `json:"body"`
		Lang     string `json:"lang"`
		Navigate string `json:"navigate"`
		Tag      string `json:"tag"`
	} `json:"notification"`
	Raw string `json:"-"`
}

// Server is the push service.
type Server struct {
	URL string // its origin
	t   *testing.T

	mu      sync.Mutex
	devices map[string]*Device // by path
}

// Device is a browser that has subscribed.
type Device struct {
	Endpoint, P256dh, Auth string // as the browser reports them

	key  *ecdh.PrivateKey
	auth []byte
	srv  *Server

	answer   int
	header   http.Header
	got      []Message
	attempts int
}

// Start runs a push service until the test ends.
func Start(t *testing.T) *Server {
	s := &Server{t: t, devices: map[string]*Device{}}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

// Subscribe makes a device.
func (s *Server) Subscribe() *Device {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		s.t.Fatal(err)
	}
	secret := make([]byte, 16)
	rand.Read(secret) //nolint:errcheck // never fails
	s.mu.Lock()
	defer s.mu.Unlock()
	path := fmt.Sprintf("/push/%d", len(s.devices)+1)
	d := &Device{Endpoint: s.URL + path, P256dh: b64.EncodeToString(key.PublicKey().Bytes()), Auth: b64.EncodeToString(secret),
		key: key, auth: secret, srv: s, answer: http.StatusCreated}
	s.devices[path] = d
	return d
}

// Body is what the app sends to switch notifications on.
func (d *Device) Body(name string) map[string]any {
	return map[string]any{"endpoint": d.Endpoint, "keys": map[string]string{"p256dh": d.P256dh, "auth": d.Auth}, "name": name}
}

// Answer makes the service answer with this status from now on.
func (d *Device) Answer(status int, header http.Header) {
	d.srv.mu.Lock()
	defer d.srv.mu.Unlock()
	d.answer, d.header = status, header
}

// Take returns what the device has got since the last call.
func (d *Device) Take() []Message {
	d.srv.mu.Lock()
	defer d.srv.mu.Unlock()
	got := d.got
	d.got = nil
	return got
}

// Attempts counts the requests for the device, taken or not.
func (d *Device) Attempts() int {
	d.srv.mu.Lock()
	defer d.srv.mu.Unlock()
	return d.attempts
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	refuse := func(status int, format string, args ...any) {
		s.t.Errorf("push service: "+format, args...)
		w.WriteHeader(status)
	}
	d := s.devices[r.URL.Path]
	if d == nil {
		refuse(404, "nobody at %s", r.URL.Path)
		return
	}
	d.attempts++
	if r.Method != http.MethodPost || r.Header.Get("Content-Encoding") != "aes128gcm" || r.Header.Get("Urgency") != "high" {
		refuse(400, "%s with %v", r.Method, r.Header)
		return
	}
	if ttl, err := strconv.Atoi(r.Header.Get("TTL")); err != nil || ttl <= 0 {
		refuse(400, "TTL %q", r.Header.Get("TTL"))
		return
	}
	if err := CheckAuthorization(r.Header.Get("Authorization"), s.URL, time.Now()); err != nil {
		refuse(403, "%v", err)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil || len(body) > 4096 {
		refuse(413, "%d bytes, %v", len(body), err)
		return
	}
	plain, err := push.Decrypt(body, d.key, d.auth)
	if err != nil {
		refuse(400, "cannot decrypt: %v", err)
		return
	}
	for k, v := range d.header {
		w.Header()[k] = v
	}
	if d.answer < 300 {
		m := Message{Raw: string(plain)}
		if err := json.Unmarshal(plain, &m); err != nil {
			refuse(400, "%q: %v", plain, err)
			return
		}
		d.got = append(d.got, m)
	}
	w.WriteHeader(d.answer)
}

// CheckAuthorization verifies a VAPID header: the signature, and the claims against the push
// service's origin and clock.
func CheckAuthorization(header, origin string, now time.Time) error {
	rest, ok := strings.CutPrefix(header, "vapid ")
	if !ok {
		return fmt.Errorf("Authorization %q", header) //nolint:staticcheck // the header's name
	}
	params := map[string]string{}
	for p := range strings.SplitSeq(rest, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(p), "=")
		params[k] = v
	}
	parts := strings.Split(params["t"], ".")
	key, err := b64.DecodeString(params["k"])
	if len(parts) != 3 || err != nil {
		return fmt.Errorf("t or k is malformed")
	}
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), key)
	if err != nil {
		return err
	}
	sig, err := b64.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return fmt.Errorf("the signature has %d bytes, %v", len(sig), err)
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(public, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return fmt.Errorf("the signature is wrong")
	}
	var head struct{ Typ, Alg string }
	var claims struct {
		Aud, Sub string
		Exp      int64
	}
	for i, into := range []any{&head, &claims} {
		raw, err := b64.DecodeString(parts[i])
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, into); err != nil {
			return err
		}
	}
	left := time.Unix(claims.Exp, 0).Sub(now)
	if head.Typ != "JWT" || head.Alg != "ES256" || claims.Aud != origin || left <= 0 || left > 24*time.Hour ||
		(!strings.HasPrefix(claims.Sub, "mailto:") && !strings.HasPrefix(claims.Sub, "https://")) {
		return fmt.Errorf("header %+v, claims %+v", head, claims)
	}
	return nil
}

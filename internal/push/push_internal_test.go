package push

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/store"
)

func unb64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := b64.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The example of RFC 8291, section 5 and appendix A.
func TestEncryptRFC8291(t *testing.T) {
	const plain = "When I grow up, I want to be a watermelon"
	const want = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27ml" +
		"mlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPT" +
		"pK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	auth := unb64(t, "BTBZMqHH6r4Tts7J_aSIgg")
	p256dh := unb64(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")
	sender, err := ecdh.P256().NewPrivateKey(unb64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := encrypt([]byte(plain), p256dh, auth, sender, unb64(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	if b64.EncodeToString(got) != want {
		t.Errorf("got  %s\nwant %s", b64.EncodeToString(got), want)
	}
	receiver, err := ecdh.P256().NewPrivateKey(unb64(t, "q1dXpw3UpT5VOmu_cf_v6ih07Aems3njxI-JWgLcM94"))
	if err != nil {
		t.Fatal(err)
	}
	if back, err := Decrypt(unb64(t, want), receiver, auth); err != nil || string(back) != plain {
		t.Errorf("decrypted %q, %v", back, err)
	}
	if _, err := Decrypt(unb64(t, want), receiver, make([]byte, 16)); err == nil {
		t.Error("decrypted with a wrong secret")
	}
}

func TestEncryptEachTimeAnew(t *testing.T) {
	receiver, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	public := receiver.PublicKey().Bytes()
	a, err := Encrypt([]byte("hallo"), public, auth)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Encrypt([]byte("hallo"), public, auth)
	if bytes.Equal(a[:headerSize], b[:headerSize]) || bytes.Equal(a[:16], b[:16]) || bytes.Equal(a[21:headerSize], b[21:headerSize]) {
		t.Error("two messages share the salt or the sender's key")
	}
	full, err := Encrypt(bytes.Repeat([]byte("x"), MaxPayload), public, auth)
	if err != nil || len(full) != 4096 {
		t.Errorf("the longest message has %d bytes, %v", len(full), err)
	}
	if _, err := Encrypt(bytes.Repeat([]byte("x"), MaxPayload+1), public, auth); err == nil {
		t.Error("took a message that is too long")
	}
	off := bytes.Clone(public)
	off[64] ^= 1
	for name, keys := range map[string][2][]byte{"not on the curve": {off, auth}, "short key": {public[:64], auth}, "no key": {nil, auth}, "short secret": {public, auth[:15]}} {
		if _, err := Encrypt([]byte("x"), keys[0], keys[1]); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCheckEndpoint(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://web.push.apple.com/QGuQyavXutnMH":                       true,
		"https://fcm.googleapis.com/fcm/send/abc:def":                    true,
		"https://fcm.googleapis.com:443/wp/abc":                          true,
		"https://updates.push.services.mozilla.com/wpush/v2/gAAA":        true,
		"https://wns2-par02p.notify.windows.com/w/?token=BQYAAA%3d":      true,
		"http://fcm.googleapis.com/fcm/send/abc":                         false,
		"https://fcm.googleapis.com:8443/fcm/send/abc":                   false,
		"https://fcm.googleapis.com.example.org/x":                       false,
		"https://example.org/fcm.googleapis.com":                         false,
		"https://example.org#.push.apple.com":                            false,
		"https://example.org?.push.apple.com":                            false,
		"https://fcm.googleapis.com@127.0.0.1/x":                         false,
		"https://user@" + "fcm.googleapis.com/x":                         false,
		"https://evilpush.apple.com/x":                                   false,
		"https://.push.apple.com/x":                                      false,
		"https://storage.googleapis.com/x":                               false,
		"https://127.0.0.1/x":                                            false,
		"https://[::1]/x":                                                false,
		"https://192.168.1.5/x":                                          false,
		"http://localhost:8080/api/v1/me":                                false,
		"file:///etc/passwd":                                             false,
		"https:fcm.googleapis.com/x":                                     false,
		"":                                                               false,
		"https://web.push.apple.com/" + strings.Repeat("a", maxEndpoint): false,
	} {
		if _, err := checkEndpoint(raw, ""); (err == nil) != ok {
			t.Errorf("%.80q: %v, want ok %v", raw, err, ok)
		}
	}
	if _, err := checkEndpoint("http://127.0.0.1:9/x", "http://127.0.0.1:9"); err != nil {
		t.Errorf("the origin for tests: %v", err)
	}
	if _, err := checkEndpoint("http://127.0.0.1:91/x", "http://127.0.0.1:9"); err == nil {
		t.Error("another port than the origin for tests")
	}
}

func TestPublicAddressesOnly(t *testing.T) {
	for addr, ok := range map[string]bool{
		"17.188.143.34": true, "2a00:1450:4001:80b::200a": true,
		"127.0.0.1": false, "10." + "0.0.1": false, "172." + "16.0.1": false, "192.168.1.5": false, "169.254.169.254": false, "100.100.1.1": false,
		"0.0.0.0": false, "0.1.2.3": false, "224.0.0.1": false, "255.255.255.255": false,
		"::1": false, "::": false, "fe80::1": false, "fd00::1": false, "::ffff:192.168.1.5": false, "ff02::1": false,
	} {
		if isPublic(netip.MustParseAddr(addr)) != ok {
			t.Errorf("%s: public %v, want %v", addr, !ok, ok)
		}
	}

	// The client that is used without a proxy does not connect to this machine, even under an allowed name.
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer srv.Close()
	if _, err := newSender("").direct.Get(srv.URL); err == nil || hit {
		t.Errorf("connected to a local address: %v", err)
	}
}

func testIdentity(t *testing.T) *Identity {
	t.Helper()
	key, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	id, err := NewIdentity(key, "https://bee.example.org")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSendAnswers(t *testing.T) {
	var status int
	var header http.Header
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		for k, v := range header {
			w.Header()[k] = v
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	id, s := testIdentity(t), newSender(srv.URL)
	receiver, _ := ecdh.P256().GenerateKey(rand.Reader)
	to := store.PushSubscription{Endpoint: srv.URL + "/secret-address", P256dh: receiver.PublicKey().Bytes(), Auth: make([]byte, 16)}
	for _, c := range []struct {
		status          int
		header          http.Header
		gone, permanent bool
		wait            time.Duration
	}{
		{status: 404, gone: true, permanent: true}, {status: 410, gone: true, permanent: true},
		{status: 400, permanent: true}, {status: 403, permanent: true}, {status: 413, permanent: true},
		{status: 302, header: http.Header{"Location": {"/elsewhere"}}, permanent: true},
		{status: 429, header: http.Header{"Retry-After": {"120"}}, wait: 2 * time.Minute},
		{status: 503}, {status: 500, header: http.Header{"Retry-After": {"99999999"}}, wait: lifetime},
	} {
		status, header, hits = c.status, c.header, 0
		err := s.Send(context.Background(), id, to, []byte("{}"), time.Now())
		var pe *Error
		if !errors.As(err, &pe) || pe.Status != c.status || pe.Gone != c.gone || pe.Permanent != c.permanent || pe.RetryAfter != c.wait || hits != 1 {
			t.Errorf("%d: %+v after %d requests", c.status, pe, hits)
		}
		if strings.Contains(err.Error(), "secret-address") {
			t.Errorf("the error names the address: %v", err)
		}
	}
	status, header = 201, nil
	if err := s.Send(context.Background(), id, to, []byte("{}"), time.Now()); err != nil {
		t.Error(err)
	}
	srv.Close()
	var pe *Error
	if err := s.Send(context.Background(), id, to, []byte("{}"), time.Now()); !errors.As(err, &pe) || pe.Permanent || strings.Contains(err.Error(), "secret-address") {
		t.Errorf("without an answer: %v", err)
	}
	to.Endpoint = "https://example.org/x"
	if err := s.Send(context.Background(), id, to, []byte("{}"), time.Now()); !errors.As(err, &pe) || !pe.Permanent {
		t.Errorf("an unknown push service: %v", err)
	}
}

func TestTokenIsReused(t *testing.T) {
	id := testIdentity(t)
	now := time.Now()
	a, _ := id.Authorization("https://web.push.apple.com", now)
	b, _ := id.Authorization("https://web.push.apple.com", now.Add(5*time.Hour))
	c, _ := id.Authorization("https://web.push.apple.com", now.Add(7*time.Hour))
	other, _ := id.Authorization("https://fcm.googleapis.com", now)
	if a != b || a == c || a == other {
		t.Error("a token serves one push service for six hours")
	}
}

func TestEncodeIsShort(t *testing.T) {
	long := strings.Repeat("\u2028", 500) // six bytes each in JSON
	raw, err := encode(notification{Title: long, Body: long, Navigate: "https://bee.example.org/t/BEE-1"})
	if err != nil || len(raw) > MaxPayload || !utf8.ValidString(raw) {
		t.Errorf("%d bytes, %v", len(raw), err)
	}
	if raw, _ := encode(notification{Title: `Bad & "Flur" <1. OG>`}); !strings.Contains(raw, `Bad & \"Flur\" <1. OG>`) {
		t.Errorf("escaped: %s", raw)
	}
}

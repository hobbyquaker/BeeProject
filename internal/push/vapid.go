package push

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

var b64 = base64.RawURLEncoding

// Identity is the instance's key pair towards the push services. Browsers tie a subscription to its
// public key: with another one the devices have to switch notifications on again.
type Identity struct {
	key     *ecdsa.PrivateKey
	public  string
	contact string // the "sub" of the tokens

	mu     sync.Mutex
	tokens map[string]token // by the push service's origin
}

type token struct {
	value string
	from  time.Time
}

const (
	// A token is valid for less than the day that is allowed, and used for half of that: Apple
	// refuses servers that make a new one all the time.
	tokenLife  = 12 * time.Hour
	tokenReuse = 6 * time.Hour
)

// NewKey makes the private key of an instance.
func NewKey() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return key.Bytes()
}

// NewIdentity reads a private key of NewKey. contact is an https or mailto address.
func NewIdentity(private []byte, contact string) (*Identity, error) {
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), private)
	if err != nil {
		return nil, fmt.Errorf("push: the instance's key is damaged: %w", err)
	}
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return nil, err
	}
	return &Identity{key: key, public: b64.EncodeToString(public), contact: contact, tokens: map[string]token{}}, nil
}

// PublicKey is what the browser subscribes with, in base64url.
func (id *Identity) PublicKey() string { return id.public }

// Authorization is the header for a request to the push service with this origin.
func (id *Identity) Authorization(origin string, now time.Time) (string, error) {
	id.mu.Lock()
	defer id.mu.Unlock()
	t, ok := id.tokens[origin]
	if !ok || now.Before(t.from) || now.Sub(t.from) > tokenReuse {
		value, err := id.sign(origin, now.Add(tokenLife))
		if err != nil {
			return "", err
		}
		t = token{value, now}
		id.tokens[origin] = t
	}
	return "vapid t=" + t.value + ", k=" + id.public, nil
}

// sign makes the JSON Web Token (ES256) of RFC 8292.
func (id *Identity) sign(origin string, expires time.Time) (string, error) {
	claims, err := json.Marshal(struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}{origin, expires.Unix(), id.contact})
	if err != nil {
		return "", err
	}
	text := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(text))
	r, s, err := ecdsa.Sign(rand.Reader, id.key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return text + "." + b64.EncodeToString(sig), nil
}

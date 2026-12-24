package mail

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
)

// The unsubscribe link of a mail carries a token: "v1.<user id>.<kind of mail>.<signature>". It
// is signed with a key only this instance has, names one user and one kind of mail, and is good
// for exactly one thing: switching that kind of mail off for that user. It is not a session and
// opens nothing. It does not expire, because a mail may be read months later.

// Signer makes and checks unsubscribe tokens.
type Signer struct{ key []byte }

// NewSigner returns a signer for the instance's key.
func NewSigner(key []byte) Signer { return Signer{key: key} }

func (s Signer) sign(payload string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte("beeproject unsubscribe\n" + payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Token returns the token for a user and a kind of mail (store.MailBundle or store.MailDigest).
func (s Signer) Token(userID int64, kind string) string {
	payload := "v1." + strconv.FormatInt(userID, 10) + "." + kind
	return payload + "." + s.sign(payload)
}

// Verify checks a token and returns what it names.
func (s Signer) Verify(token string) (userID int64, kind string, ok bool) {
	if len(s.key) == 0 || len(token) > 200 {
		return 0, "", false
	}
	i := strings.LastIndexByte(token, '.')
	if i < 0 {
		return 0, "", false
	}
	payload, sig := token[:i], token[i+1:]
	if !hmac.Equal([]byte(sig), []byte(s.sign(payload))) {
		return 0, "", false
	}
	parts := strings.Split(payload, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return 0, "", false
	}
	userID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || userID < 1 {
		return 0, "", false
	}
	return userID, parts[2], true
}

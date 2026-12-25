// Package push sends notifications to phones and browsers through Web Push (roadmap item 100;
// docs/api.md, Notifications on the phone): the encryption of a message for one browser (RFC 8291), the
// server's signature towards the push services (VAPID, RFC 8292), the request (RFC 8030) and the
// clockwork of the queue. The standard library has all the cryptography it takes.
package push

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	// recordSize is the "rs" of the one record a message is; also the most a push service has to take.
	recordSize = 4096
	// headerSize: salt, record size, length of the key id, the key id (a public key).
	headerSize = 16 + 4 + 1 + 65
	// MaxPayload is how long a message can be before its encryption: the delimiter and the tag of
	// AES-GCM take 17 bytes.
	MaxPayload = recordSize - headerSize - 17
)

// CheckKeys says whether p256dh and auth can be a browser's public key and secret.
func CheckKeys(p256dh, auth []byte) error {
	if _, err := ecdh.P256().NewPublicKey(p256dh); err != nil {
		return errors.New("push: p256dh is not a point of P-256")
	}
	if len(auth) != 16 {
		return errors.New("push: auth is not 16 bytes long")
	}
	return nil
}

// Encrypt encrypts a message for the browser with these keys. Every call uses a new key pair and salt.
func Encrypt(payload, p256dh, auth []byte) ([]byte, error) {
	sender, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return encrypt(payload, p256dh, auth, sender, salt)
}

func encrypt(payload, p256dh, auth []byte, sender *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(payload) > MaxPayload {
		return nil, fmt.Errorf("push: the message has %d bytes, at most %d fit", len(payload), MaxPayload)
	}
	if err := CheckKeys(p256dh, auth); err != nil {
		return nil, err
	}
	receiver, err := ecdh.P256().NewPublicKey(p256dh)
	if err != nil {
		return nil, err
	}
	secret, err := sender.ECDH(receiver)
	if err != nil {
		return nil, err
	}
	public := sender.PublicKey().Bytes()
	aead, nonce, err := contentKey(secret, auth, p256dh, public, salt)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Write(salt)
	binary.Write(&out, binary.BigEndian, uint32(recordSize)) //nolint:errcheck // a buffer takes everything
	out.WriteByte(byte(len(public)))
	out.Write(public)
	// 2 is the delimiter of the last record; no padding follows.
	plain := append(bytes.Clone(payload), 2)
	return aead.Seal(out.Bytes(), nonce, plain, nil), nil
}

// contentKey derives the cipher and its nonce (RFC 8291, section 3.4).
func contentKey(secret, auth, receiver, sender, salt []byte) (cipher.AEAD, []byte, error) {
	info := "WebPush: info\x00" + string(receiver) + string(sender)
	ikm, err := hkdf.Key(sha256.New, secret, auth, info, 32)
	if err != nil {
		return nil, nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, nil, err
	}
	key, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	aead, err := cipher.NewGCM(block)
	return aead, nonce, err
}

// Decrypt is the browser's side. The server never needs it; tests prove with it what was sent.
func Decrypt(body []byte, receiver *ecdh.PrivateKey, auth []byte) ([]byte, error) {
	if len(body) < headerSize || body[20] != 65 {
		return nil, errors.New("push: not a message of one sender key")
	}
	public := body[21:headerSize]
	sender, err := ecdh.P256().NewPublicKey(public)
	if err != nil {
		return nil, err
	}
	secret, err := receiver.ECDH(sender)
	if err != nil {
		return nil, err
	}
	aead, nonce, err := contentKey(secret, auth, receiver.PublicKey().Bytes(), public, body[:16])
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, nonce, body[headerSize:], nil)
	if err != nil {
		return nil, err
	}
	plain = bytes.TrimRight(plain, "\x00")
	if len(plain) == 0 || plain[len(plain)-1] != 2 {
		return nil, errors.New("push: no delimiter at the end of the record")
	}
	return plain[:len(plain)-1], nil
}

package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"
)

// SessionLifetime is how long a session lives from the sign-in on, whatever its use (D-28): after
// that the browser has to go through the identity provider again, which decides who still may.
const SessionLifetime = 30 * 24 * time.Hour

// lastSeenAfter: last_seen_at is written at most this often, so that a busy client does not
// cause a write per request.
const lastSeenAfter = time.Hour

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateSession stores a new session for the user and returns the opaque token for the cookie.
// Only the token's SHA-256 is stored.
func (s *Store) CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
		hashToken(token), userID, now, now, TimeOf(now.Add(ttl)))
	if err != nil {
		return "", err
	}
	return token, nil
}

// SessionUser returns the user of a valid session, or ErrNotFound. Using a session does not extend
// it. The creation counts besides expires_at, because earlier versions moved expires_at forward
// with every use: such a session ends 30 days after it was created like any other.
func (s *Store) SessionUser(ctx context.Context, token string) (*User, error) {
	if token == "" {
		return nil, ErrNotFound
	}
	hash := hashToken(token)
	now := s.now()
	var lastSeen Time
	u := &User{}
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.name, u.email, u.avatar_url, s.last_seen_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND s.created_at > ?`, hash, now, TimeOf(now.Add(-SessionLifetime))).
		Scan(&u.ID, &u.Name, &u.Email, &u.AvatarURL, &lastSeen)
	if err != nil {
		return nil, notFound(err)
	}
	if now.Sub(lastSeen.Time) > lastSeenAfter {
		if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?`, now, hash); err != nil {
			return nil, err
		}
	}
	return u, nil
}

// DeleteSessionsOfUser ends every session of a user, and the notifications on all their devices, and returns how many.
func (s *Store) DeleteSessionsOfUser(ctx context.Context, userID int64) (int64, error) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE user_id = ?`, userID); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteSessionsOfIssuer ends every session of the users of one issuer and returns how many.
func (s *Store) DeleteSessionsOfIssuer(ctx context.Context, issuer string) (int64, error) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE user_id IN (SELECT id FROM users WHERE issuer = ?)`, issuer); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id IN (SELECT id FROM users WHERE issuer = ?)`, issuer)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteSession ends a session because its user signs out, and with it the notifications on that
// device (push.go). Unknown tokens are fine. A session that expires leaves them on for a while.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE session_hash = ?`, hashToken(token)); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	return err
}

// DeleteExpiredSessions removes sessions past their end and returns how many.
func (s *Store) DeleteExpiredSessions(ctx context.Context) (int64, error) {
	now := s.now()
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ? OR created_at <= ?`, now, TimeOf(now.Add(-SessionLifetime)))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

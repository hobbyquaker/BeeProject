package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/events"
)

// Identity is what a sign-in knows about a user.
type Identity struct {
	Issuer    string
	Subject   string
	Name      string
	Email     string
	AvatarURL string // empty: none
}

// UpsertUser creates the user for (issuer, subject) or refreshes name, e-mail and the sign-in's
// picture, and stamps the login time. A picture uploaded in BeeProject stays the one shown (D-25).
func (s *Store) UpsertUser(ctx context.Context, q Queryer, id Identity) (*User, error) {
	var picture any
	if id.AvatarURL != "" {
		picture = id.AvatarURL
	}
	now := Now()
	row := q.QueryRowContext(ctx, `
		INSERT INTO users (issuer, subject, name, email, avatar_url, picture_url, created_at, last_login_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (issuer, subject) DO UPDATE SET
			name = excluded.name, email = excluded.email, picture_url = excluded.picture_url,
			avatar_url = CASE WHEN EXISTS (SELECT 1 FROM user_avatars a WHERE a.user_id = users.id)
				THEN users.avatar_url ELSE excluded.picture_url END,
			last_login_at = excluded.last_login_at
		RETURNING id, name, email, avatar_url`,
		id.Issuer, id.Subject, strings.TrimSpace(id.Name), strings.TrimSpace(id.Email), picture, picture, now, now)
	return scanUser(row)
}

// AvatarURLPrefix plus the key of an uploaded picture is its address (docs/api.md, Session and
// users). The key is new with every upload, so the address can be cached for good.
const AvatarURLPrefix = "/api/v1/avatars/"

// Avatar is an uploaded profile picture as it is served.
type Avatar struct {
	Key       string
	Image     []byte
	CreatedAt Time
}

// SetAvatar stores the user's uploaded picture (an image the server encoded itself, see
// internal/avatar) in place of any earlier one, makes it the picture shown and tells every
// open session (user.updated).
func (s *Store) SetAvatar(ctx context.Context, userID int64, image []byte) (*User, error) {
	key := make([]byte, 16)
	rand.Read(key) //nolint:errcheck // never fails, see crypto/rand
	var user *User
	err := s.Tx(ctx, func(tx *Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_avatars (user_id, key, image, created_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (user_id) DO UPDATE SET key = excluded.key, image = excluded.image, created_at = excluded.created_at`,
			userID, hex.EncodeToString(key), image, Now()); err != nil {
			return err
		}
		var err error
		user, err = scanUser(tx.QueryRowContext(ctx, `UPDATE users SET avatar_url = ? WHERE id = ?
			RETURNING id, name, email, avatar_url`, AvatarURLPrefix+hex.EncodeToString(key), userID))
		tx.AfterCommit(func() { s.publishUser(user) })
		return err
	})
	return user, err
}

// RemoveAvatar deletes the user's uploaded picture, if any; the picture of the sign-in, if any,
// is shown again.
func (s *Store) RemoveAvatar(ctx context.Context, userID int64) (*User, error) {
	var user *User
	err := s.Tx(ctx, func(tx *Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM user_avatars WHERE user_id = ?`, userID)
		if err != nil {
			return err
		}
		user, err = scanUser(tx.QueryRowContext(ctx, `UPDATE users SET avatar_url = picture_url WHERE id = ?
			RETURNING id, name, email, avatar_url`, userID))
		if n, _ := res.RowsAffected(); n > 0 {
			tx.AfterCommit(func() { s.publishUser(user) })
		}
		return err
	})
	return user, err
}

// AvatarByKey returns an uploaded picture, or ErrNotFound: also for the key of a picture that
// has been replaced.
func (s *Store) AvatarByKey(ctx context.Context, q Queryer, key string) (*Avatar, error) {
	a := Avatar{Key: key}
	err := q.QueryRowContext(ctx, `SELECT image, created_at FROM user_avatars WHERE key = ?`, key).Scan(&a.Image, &a.CreatedAt)
	return &a, notFound(err)
}

// publishUser sends user.updated to everybody: all users see each other.
func (s *Store) publishUser(u *User) {
	s.hub.PublishToAll(events.UserUpdated, map[string]any{"actor_id": u.ID, "user": u})
}

type rowScanner interface{ Scan(dest ...any) error }

func scanUser(row rowScanner) (*User, error) {
	var u User
	if err := row.Scan(&u.ID, &u.Name, &u.Email, &u.AvatarURL); err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

// User returns one user, or ErrNotFound.
func (s *Store) User(ctx context.Context, q Queryer, id int64) (*User, error) {
	return scanUser(q.QueryRowContext(ctx, `SELECT id, name, email, avatar_url FROM users WHERE id = ?`, id))
}

// Users returns all users of the instance by name.
func (s *Store) Users(ctx context.Context, q Queryer) ([]User, error) {
	return queryUsers(ctx, q, `SELECT id, name, email, avatar_url FROM users ORDER BY name COLLATE NOCASE, id`)
}

// UserByIdentity returns the user a sign-in belongs to, or ErrNotFound.
func (s *Store) UserByIdentity(ctx context.Context, q Queryer, issuer, subject string) (*User, error) {
	return scanUser(q.QueryRowContext(ctx, `SELECT id, name, email, avatar_url FROM users WHERE issuer = ? AND subject = ?`, issuer, subject))
}

// UsersByID returns the users with the given ids as a map; unknown ids are simply missing.
// Handy for filling author/actor/uploader fields after a query that selected only the ids.
func (s *Store) UsersByID(ctx context.Context, q Queryer, ids []int64) (map[int64]*User, error) {
	out := make(map[int64]*User, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	ph, args := In(ids)
	list, err := queryUsers(ctx, q, `SELECT id, name, email, avatar_url FROM users WHERE id IN (`+ph+`)`, args...)
	if err != nil {
		return nil, err
	}
	for i := range list {
		out[list[i].ID] = &list[i]
	}
	return out, nil
}

func queryUsers(ctx context.Context, q Queryer, query string, args ...any) ([]User, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *u)
	}
	return list, rows.Err()
}

// nullableUser turns the columns of a LEFT JOINed user into a *User.
type nullableUser struct {
	ID        sql.NullInt64
	Name      sql.NullString
	Email     sql.NullString
	AvatarURL *string
}

func (n *nullableUser) dest() []any { return []any{&n.ID, &n.Name, &n.Email, &n.AvatarURL} }

func (n *nullableUser) user() *User {
	if !n.ID.Valid {
		return nil
	}
	return &User{ID: n.ID.Int64, Name: n.Name.String, Email: n.Email.String, AvatarURL: n.AvatarURL}
}

-- Profile pictures uploaded in BeeProject (item 40, D-25).

-- users.avatar_url stays what every query reads: the picture to show. It is the uploaded picture's
-- address while the user has a row in user_avatars, and the sign-in's picture otherwise.
-- picture_url remembers the OIDC `picture` claim of the last sign-in, to fall back to when an
-- upload is removed.
ALTER TABLE users ADD COLUMN picture_url TEXT;
UPDATE users SET picture_url = avatar_url;

-- The picture itself: a small square JPEG the server encoded (internal/avatar), a few dozen
-- kilobytes. It lives in the database so that it is saved and restored with the user.
CREATE TABLE user_avatars (
    user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    key        TEXT NOT NULL UNIQUE,         -- random; the address is /api/v1/avatars/<key>
    image      BLOB NOT NULL,
    created_at TEXT NOT NULL
);

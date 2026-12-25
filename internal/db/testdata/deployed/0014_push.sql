-- Notifications on the phone (item 100): Web Push. The instance's key pair for it is in instance_secrets
-- ('vapid_private_key'); the server makes it when it is first needed.

-- A browser or an installed app that a person has switched notifications on in. One endpoint belongs to one person:
-- who switches it on there next takes it over.
CREATE TABLE push_subscriptions (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint     TEXT NOT NULL UNIQUE,  -- where the push service takes messages for it; whoever knows it could send there
    p256dh       BLOB NOT NULL,         -- the browser's public key, 65 bytes
    auth         BLOB NOT NULL,         -- the browser's authentication secret, 16 bytes
    name         TEXT NOT NULL,         -- "iPhone"
    session_hash TEXT NOT NULL,         -- the session that last used it (sessions.token_hash): signing out there ends it
    created_at   TEXT NOT NULL,
    seen_at      TEXT NOT NULL          -- when the app was last opened there
);
CREATE INDEX push_subscriptions_user ON push_subscriptions(user_id);
CREATE INDEX push_subscriptions_session ON push_subscriptions(session_hash);

-- What the push services have not taken yet; a row goes when they have, or when it is given up.
CREATE TABLE push_outbox (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    subscription_id INTEGER NOT NULL REFERENCES push_subscriptions(id) ON DELETE CASCADE,
    payload         TEXT NOT NULL,      -- the message before its encryption
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TEXT NOT NULL,
    created_at      TEXT NOT NULL
);
CREATE INDEX push_outbox_due ON push_outbox(next_attempt_at);
CREATE INDEX push_outbox_subscription ON push_outbox(subscription_id);

-- Which kinds of notification are pushed, like the email_… columns.
ALTER TABLE user_settings ADD COLUMN push_assigned INTEGER NOT NULL DEFAULT 1 CHECK (push_assigned IN (0, 1));
ALTER TABLE user_settings ADD COLUMN push_mentioned INTEGER NOT NULL DEFAULT 1 CHECK (push_mentioned IN (0, 1));
ALTER TABLE user_settings ADD COLUMN push_commented INTEGER NOT NULL DEFAULT 1 CHECK (push_commented IN (0, 1));
ALTER TABLE user_settings ADD COLUMN push_unblocked INTEGER NOT NULL DEFAULT 1 CHECK (push_unblocked IN (0, 1));
ALTER TABLE user_settings ADD COLUMN push_changed INTEGER NOT NULL DEFAULT 1 CHECK (push_changed IN (0, 1));

-- NULL: not looked at for a push yet. Nothing from before this migration is pushed.
ALTER TABLE notifications ADD COLUMN push_at TEXT;
UPDATE notifications SET push_at = created_at;
CREATE INDEX notifications_push_pending ON notifications(user_id, id) WHERE push_at IS NULL;

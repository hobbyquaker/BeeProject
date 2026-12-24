-- Watching, bundled e-mail and the summary (item 66, D-29).

-- Who watches a task. A row with watching = 0 is a watch the user ended: it is remembered, so the
-- automatic reasons "created" and "commented" (and a watch on the whole project) do not bring the
-- task back; a new assignment or mention does.
CREATE TABLE task_watches (
    task_id    INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    watching   INTEGER NOT NULL CHECK (watching IN (0, 1)),
    reason     TEXT NOT NULL CHECK (reason IN ('manual', 'created', 'assigned', 'commented', 'mentioned')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (task_id, user_id)
) WITHOUT ROWID;
CREATE INDEX task_watches_user ON task_watches(user_id);

-- Who watches every task of a project, also the ones created later.
CREATE TABLE project_watches (
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    PRIMARY KEY (project_id, user_id)
) WITHOUT ROWID;
CREATE INDEX project_watches_user ON project_watches(user_id);

-- Leaving a project ends the watches in it, whichever way the membership goes away.
CREATE TRIGGER project_members_end_watches AFTER DELETE ON project_members
BEGIN
    DELETE FROM project_watches WHERE project_id = OLD.project_id AND user_id = OLD.user_id;
    DELETE FROM task_watches WHERE user_id = OLD.user_id
        AND task_id IN (SELECT id FROM tasks WHERE project_id = OLD.project_id);
END;

-- People who are involved in a task that exists already watch it, as they would had they become
-- involved after this migration (mentions aside: those are not stored).
INSERT OR IGNORE INTO task_watches (task_id, user_id, watching, reason, created_at, updated_at)
SELECT t.id, t.assignee_id, 1, 'assigned', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
  FROM tasks t JOIN project_members m ON m.project_id = t.project_id AND m.user_id = t.assignee_id;
INSERT OR IGNORE INTO task_watches (task_id, user_id, watching, reason, created_at, updated_at)
SELECT t.id, t.created_by, 1, 'created', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
  FROM tasks t JOIN project_members m ON m.project_id = t.project_id AND m.user_id = t.created_by;
INSERT OR IGNORE INTO task_watches (task_id, user_id, watching, reason, created_at, updated_at)
SELECT DISTINCT t.id, c.author_id, 1, 'commented', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
  FROM comments c JOIN tasks t ON t.id = c.task_id
  JOIN project_members m ON m.project_id = t.project_id AND m.user_id = c.author_id;

-- Personal settings. A user without a row has the defaults; locale and timezone are NULL until the
-- user (the interface, on first use) has set them, and the server's defaults apply meanwhile.
CREATE TABLE user_settings (
    user_id             INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    locale              TEXT CHECK (locale IN ('de', 'en')),
    timezone            TEXT,                                  -- IANA name
    email_enabled       INTEGER NOT NULL DEFAULT 1 CHECK (email_enabled IN (0, 1)),
    email_assigned      INTEGER NOT NULL DEFAULT 1 CHECK (email_assigned IN (0, 1)),
    email_mentioned     INTEGER NOT NULL DEFAULT 1 CHECK (email_mentioned IN (0, 1)),
    email_commented     INTEGER NOT NULL DEFAULT 1 CHECK (email_commented IN (0, 1)),
    email_unblocked     INTEGER NOT NULL DEFAULT 1 CHECK (email_unblocked IN (0, 1)),
    email_changed       INTEGER NOT NULL DEFAULT 1 CHECK (email_changed IN (0, 1)),
    email_delay_minutes INTEGER NOT NULL DEFAULT 15 CHECK (email_delay_minutes IN (0, 15, 60, 240)),
    digest              TEXT NOT NULL DEFAULT 'off' CHECK (digest IN ('off', 'daily', 'weekly')),
    digest_time         TEXT NOT NULL DEFAULT '07:00',         -- HH:MM, local time in the time zone
    digest_weekday      INTEGER NOT NULL DEFAULT 1 CHECK (digest_weekday BETWEEN 1 AND 7), -- 1 = Monday
    -- When the summary was switched on or its schedule last changed: no summary is sent for a moment
    -- before it, so choosing 07:00 at ten o'clock does not send one at once.
    digest_since        TEXT,
    updated_at          TEXT NOT NULL
);

-- Every e-mail that was decided on, one row per user and period: the bundle of a window of
-- notifications (period 'n<id of its first notification>') or a summary (period: the local date it
-- was due, YYYY-MM-DD). The UNIQUE constraint is what makes "once per window, once per summary" hold
-- across restarts. A period with nothing to send is remembered as 'skipped'.
CREATE TABLE mail_outbox (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind            TEXT NOT NULL CHECK (kind IN ('bundle', 'digest')),
    period          TEXT NOT NULL,
    state           TEXT NOT NULL CHECK (state IN ('queued', 'sent', 'failed', 'skipped')),
    recipient       TEXT NOT NULL DEFAULT '',   -- the address the message goes to
    subject         TEXT NOT NULL DEFAULT '',
    message         BLOB,                       -- the complete message; removed once sent or given up
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TEXT,
    last_error      TEXT,
    created_at      TEXT NOT NULL,
    sent_at         TEXT,
    UNIQUE (user_id, kind, period)
);
CREATE INDEX mail_outbox_queue ON mail_outbox(next_attempt_at) WHERE state = 'queued';

-- Secrets the instance makes for itself. mail_token_key signs the unsubscribe links.
CREATE TABLE instance_secrets (
    name  TEXT PRIMARY KEY,
    value BLOB NOT NULL
) WITHOUT ROWID;
INSERT INTO instance_secrets (name, value) VALUES ('mail_token_key', randomblob(32));

-- Notifications get the kind 'changed' (a watched task changed), the activity row and the comment
-- they are about, and their place in the mail queue. A CHECK cannot be altered, so the table is
-- rebuilt. Nothing references it.
CREATE TABLE notifications_new (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('assigned', 'commented', 'unblocked', 'mentioned', 'changed')),
    task_id     INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    actor_id    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    read_at     TEXT,                         -- NULL: unread
    created_at  TEXT NOT NULL,
    activity_id INTEGER REFERENCES activity(id) ON DELETE SET NULL,  -- what happened, where a row tells it
    comment_id  INTEGER REFERENCES comments(id) ON DELETE SET NULL,  -- the comment, for the comment kinds
    mail_at     TEXT,                         -- NULL: waits for the user's mail window to close
    mail_id     INTEGER REFERENCES mail_outbox(id) ON DELETE SET NULL -- the mail it went into; NULL: left out
);
-- What exists was seen in the app or not, but it is from before there was mail: none of it is sent.
INSERT INTO notifications_new (id, user_id, kind, task_id, actor_id, read_at, created_at, mail_at)
SELECT id, user_id, kind, task_id, actor_id, read_at, created_at, created_at FROM notifications;
DROP TABLE notifications;
ALTER TABLE notifications_new RENAME TO notifications;
CREATE INDEX notifications_user ON notifications(user_id, id);
CREATE INDEX notifications_unread ON notifications(user_id) WHERE read_at IS NULL;
CREATE INDEX notifications_task ON notifications(task_id);
CREATE INDEX notifications_mail_pending ON notifications(user_id, id) WHERE mail_at IS NULL;
CREATE INDEX notifications_activity ON notifications(activity_id) WHERE activity_id IS NOT NULL;
CREATE INDEX notifications_comment ON notifications(comment_id) WHERE comment_id IS NOT NULL;
CREATE INDEX notifications_mail ON notifications(mail_id) WHERE mail_id IS NOT NULL;

-- The assistant (item 72, D-30): conversations, their events and proposals, the memory notes and a
-- user's own instructions. Only new tables: nothing that exists changes.

-- A conversation belongs to one user and is nobody else's to see, admins included. `state` is the
-- JSON the assistant keeps with it (usage, cost, what the person did since the last answer, what it
-- read); `transcript` is the provider's own message list as of the last complete step, byte for
-- byte, so the conversation goes on after a restart. `running` says a turn is under way: a row that
-- still says so at the start was interrupted by a restart.
CREATE TABLE assistant_conversations (
    id             TEXT PRIMARY KEY,
    user_id        INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title          TEXT NOT NULL DEFAULT '',
    lang           TEXT NOT NULL DEFAULT 'en' CHECK (lang IN ('de', 'en')),
    provider_id    TEXT NOT NULL DEFAULT '',
    provider_label TEXT NOT NULL DEFAULT '',
    provider_kind  TEXT NOT NULL DEFAULT '',
    model          TEXT NOT NULL DEFAULT '',
    seq            INTEGER NOT NULL DEFAULT 0,
    running        INTEGER NOT NULL DEFAULT 0 CHECK (running IN (0, 1)),
    state          TEXT NOT NULL DEFAULT '{}',
    transcript     BLOB,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX assistant_conversations_user ON assistant_conversations(user_id, updated_at);

-- What happened in a conversation, in order: the person's messages, pieces of the answers, tool
-- steps, usage, proposals, notes, errors. `data` is the event as the API sends it, without seq,
-- type and time.
CREATE TABLE assistant_events (
    conversation_id TEXT NOT NULL REFERENCES assistant_conversations(id) ON DELETE CASCADE,
    seq             INTEGER NOT NULL,
    type            TEXT NOT NULL,
    data            TEXT NOT NULL DEFAULT '{}',
    created_at      TEXT NOT NULL,
    PRIMARY KEY (conversation_id, seq)
) WITHOUT ROWID;

-- The proposals of a conversation: `data` is the card as shown, `plan` what applying and undoing
-- it needs (the requests, and what was there before).
CREATE TABLE assistant_proposals (
    conversation_id TEXT NOT NULL REFERENCES assistant_conversations(id) ON DELETE CASCADE,
    id              TEXT NOT NULL,
    state           TEXT NOT NULL CHECK (state IN ('proposed', 'applied', 'discarded', 'undone')),
    data            TEXT NOT NULL DEFAULT '{}',
    plan            TEXT NOT NULL DEFAULT '{}',
    updated_at      TEXT NOT NULL,
    PRIMARY KEY (conversation_id, id)
) WITHOUT ROWID;

-- The memory notes. A personal note belongs to its owner (user_id) and goes with them; a shared
-- one (user_id NULL) is the household's. author_id is who wrote or last edited it.
CREATE TABLE assistant_notes (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    scope      TEXT NOT NULL CHECK (scope IN ('personal', 'shared')),
    user_id    INTEGER REFERENCES users(id) ON DELETE CASCADE,
    author_id  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    content    TEXT NOT NULL,   -- one plain sentence, not markdown
    by         TEXT NOT NULL CHECK (by IN ('assistant', 'person')),
    after_data INTEGER NOT NULL DEFAULT 0 CHECK (after_data IN (0, 1)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    CHECK ((scope = 'personal') = (user_id IS NOT NULL))
);
CREATE INDEX assistant_notes_user ON assistant_notes(user_id);
CREATE INDEX assistant_notes_author ON assistant_notes(author_id);

-- A user's own instructions for the assistant, and whether it may keep personal notes for them.
CREATE TABLE assistant_user_settings (
    user_id      INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    instructions TEXT NOT NULL DEFAULT '',
    keep_notes   INTEGER NOT NULL DEFAULT 1 CHECK (keep_notes IN (0, 1)),
    updated_at   TEXT NOT NULL
);

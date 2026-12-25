-- The calendar subscription (item 99): one secret link per person, for a calendar program that has no
-- session. Whoever has the link reads the dates its owner may see, so only its hash is kept: it can be
-- replaced, not shown again. No row: no link.
CREATE TABLE calendar_feeds (
    user_id      INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT    NOT NULL UNIQUE,                                         -- hex SHA-256
    all_tasks    INTEGER NOT NULL DEFAULT 0 CHECK (all_tasks IN (0, 1)),          -- also those of others
    appointments INTEGER NOT NULL DEFAULT 1 CHECK (appointments IN (0, 1)),       -- with service providers
    target_dates INTEGER NOT NULL DEFAULT 1 CHECK (target_dates IN (0, 1)),       -- of the projects
    created_at   TEXT    NOT NULL,                                                -- of the link
    last_used_at TEXT                                                             -- NULL: never fetched
);

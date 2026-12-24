-- The wiki's index (item 31).

-- The wiki lives in the git repository <data dir>/wiki (docs/api.md, Wiki). These tables are only a
-- cache of it: internal/wiki replays the commits into them, and deleting all their rows is harmless.
CREATE TABLE wiki_index (
    id   INTEGER PRIMARY KEY CHECK (id = 1),
    head TEXT NOT NULL                       -- the commit the tables describe
);

CREATE TABLE wiki_revisions (
    seq          INTEGER PRIMARY KEY,        -- 1, 2, 3 … from the first commit on
    revision     TEXT NOT NULL UNIQUE,       -- commit id
    message      TEXT NOT NULL,              -- first line of the commit message
    automatic    INTEGER NOT NULL CHECK (automatic IN (0, 1)),   -- 0: the message was written by the user
    author_name  TEXT NOT NULL,
    author_email TEXT NOT NULL,
    created_at   TEXT NOT NULL
);

-- A page keeps its id through renames, moves, deletion and undeletion; that is how the history follows it.
CREATE TABLE wiki_pages (
    id       INTEGER PRIMARY KEY,
    path     TEXT UNIQUE,                    -- NULL: deleted
    title    TEXT NOT NULL DEFAULT '',
    body     TEXT NOT NULL DEFAULT '',       -- as the API delivers it (absolute links)
    blob     TEXT NOT NULL DEFAULT '',       -- git id of the file's content
    position INTEGER NOT NULL DEFAULT 0      -- rank in the whole tree, depth first
);

CREATE TABLE wiki_changes (
    seq      INTEGER NOT NULL REFERENCES wiki_revisions(seq) ON DELETE CASCADE,
    page_id  INTEGER NOT NULL REFERENCES wiki_pages(id) ON DELETE CASCADE,
    path     TEXT NOT NULL,                  -- after the change; of a deleted page: before it
    old_path TEXT,                           -- moved pages only
    title    TEXT NOT NULL,
    change   TEXT NOT NULL CHECK (change IN ('added', 'changed', 'moved', 'deleted')),
    implied  INTEGER NOT NULL CHECK (implied IN (0, 1)),   -- a side effect: moved with its parent, links rewritten
    PRIMARY KEY (page_id, seq)
) WITHOUT ROWID;
CREATE INDEX wiki_changes_seq ON wiki_changes(seq);
CREATE INDEX wiki_changes_path ON wiki_changes(path, seq);
CREATE INDEX wiki_changes_old_path ON wiki_changes(old_path, seq) WHERE old_path IS NOT NULL;

CREATE TABLE wiki_links (
    page_id INTEGER NOT NULL REFERENCES wiki_pages(id) ON DELETE CASCADE,
    target  TEXT NOT NULL,                   -- path of the page linked to, whether it exists or not
    PRIMARY KEY (page_id, target)
) WITHOUT ROWID;
CREATE INDEX wiki_links_target ON wiki_links(target);

-- Full text, rowid = wiki_pages.id. The first finds words by their beginning, the second any part of a word
-- ("heizung" in "Fußbodenheizung"). Both ignore case and accents.
CREATE VIRTUAL TABLE wiki_fts USING fts5(title, body, tokenize = "unicode61 remove_diacritics 2", prefix = '2 3');
CREATE VIRTUAL TABLE wiki_fts_parts USING fts5(title, body, tokenize = "trigram remove_diacritics 1");

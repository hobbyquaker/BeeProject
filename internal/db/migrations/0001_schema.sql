-- The complete 1.0 schema (docs/api.md, Objects).
--
-- Conventions:
--   * timestamps are TEXT in UTC, always written as 2006-01-02T15:04:05.000Z (store.Time), so
--     they sort as text; dates are TEXT YYYY-MM-DD;
--   * booleans are INTEGER 0/1; money is INTEGER cents;
--   * priority is 0 low, 1 medium, 2 high, 3 urgent (store.Priority);
--   * position columns are REAL, ordered ascending, with gaps (1024 apart) for cheap inserts.

CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    issuer        TEXT NOT NULL,
    subject       TEXT NOT NULL,
    name          TEXT NOT NULL DEFAULT '',
    email         TEXT NOT NULL DEFAULT '',
    avatar_url    TEXT,
    created_at    TEXT NOT NULL,
    last_login_at TEXT,
    UNIQUE (issuer, subject)
);

CREATE TABLE sessions (
    token_hash   TEXT PRIMARY KEY,           -- hex SHA-256 of the cookie value
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at   TEXT NOT NULL,
    last_seen_at TEXT NOT NULL,
    expires_at   TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX sessions_user ON sessions(user_id);
CREATE INDEX sessions_expires ON sessions(expires_at);

CREATE TABLE projects (
    id               INTEGER PRIMARY KEY,
    key              TEXT NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    description      TEXT NOT NULL DEFAULT '',
    archived         INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
    currency         TEXT NOT NULL DEFAULT 'EUR',
    target_date      TEXT,                        -- optional: the day of the event the project works towards
    next_task_number INTEGER NOT NULL DEFAULT 1,  -- the counter behind BEE-42; see store.NextTaskNumber
    created_by       INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE TABLE project_members (
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role       TEXT NOT NULL CHECK (role IN ('owner', 'member', 'viewer')),
    created_at TEXT NOT NULL,
    PRIMARY KEY (project_id, user_id)
) WITHOUT ROWID;
CREATE INDEX project_members_user ON project_members(user_id);

CREATE TABLE statuses (
    id         INTEGER PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    category   TEXT NOT NULL CHECK (category IN ('backlog', 'ready', 'active', 'done')),
    position   INTEGER NOT NULL,             -- 0-based order of the board's columns
    color      TEXT NOT NULL DEFAULT '#94a3b8'
);
CREATE INDEX statuses_project ON statuses(project_id, position);

CREATE TABLE labels (
    id         INTEGER PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    color      TEXT NOT NULL,
    UNIQUE (project_id, name)
);

CREATE TABLE tasks (
    id                 INTEGER PRIMARY KEY,
    project_id         INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    number             INTEGER NOT NULL,
    parent_id          INTEGER REFERENCES tasks(id) ON DELETE CASCADE,
    title              TEXT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    -- no ON DELETE action: a status in use cannot be deleted, its tasks are moved first (move_to)
    status_id          INTEGER NOT NULL REFERENCES statuses(id),
    priority           INTEGER NOT NULL DEFAULT 1 CHECK (priority BETWEEN 0 AND 3),
    assignee_id        INTEGER REFERENCES users(id) ON DELETE SET NULL,
    planned_start_date TEXT,                 -- the plan, set by the user
    due_date           TEXT,
    started_at         TEXT,                 -- what happened: set by the server on entering an active status
    completed_at       TEXT,                 -- set by the server on entering a done status
    position           REAL NOT NULL,        -- within the status column, or within the parent for subtasks
    created_by         INTEGER NOT NULL REFERENCES users(id),
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL,
    UNIQUE (project_id, number)
);
CREATE INDEX tasks_board ON tasks(project_id, status_id, position);
CREATE INDEX tasks_parent ON tasks(parent_id, position) WHERE parent_id IS NOT NULL;
CREATE INDEX tasks_status ON tasks(status_id);
CREATE INDEX tasks_assignee ON tasks(assignee_id) WHERE assignee_id IS NOT NULL;
CREATE INDEX tasks_updated ON tasks(updated_at);

CREATE TABLE task_labels (
    task_id  INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    label_id INTEGER NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
    PRIMARY KEY (task_id, label_id)
) WITHOUT ROWID;
CREATE INDEX task_labels_label ON task_labels(label_id);

-- task_id is blocked by blocked_by_id; the two may be in different projects.
CREATE TABLE task_dependencies (
    task_id       INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    blocked_by_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    created_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at    TEXT NOT NULL,
    PRIMARY KEY (task_id, blocked_by_id),
    CHECK (task_id <> blocked_by_id)
) WITHOUT ROWID;
CREATE INDEX task_dependencies_blocker ON task_dependencies(blocked_by_id);

CREATE TABLE comments (
    id         INTEGER PRIMARY KEY,
    task_id    INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    author_id  INTEGER NOT NULL REFERENCES users(id),
    body       TEXT NOT NULL,
    edited     INTEGER NOT NULL DEFAULT 0 CHECK (edited IN (0, 1)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX comments_task ON comments(task_id, id);

CREATE TABLE activity (
    id         INTEGER PRIMARY KEY,
    task_id    INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    actor_id   INTEGER NOT NULL REFERENCES users(id),
    kind       TEXT NOT NULL,
    data       TEXT NOT NULL DEFAULT '{}',   -- JSON object with human-readable values
    created_at TEXT NOT NULL
);
CREATE INDEX activity_task ON activity(task_id, id);

-- task_id NULL: an inline upload (an image in markdown) that is not listed on any task.
-- The file lives in BEE_DATA_DIR/uploads/<stored_name>; rows that go away through a cascade
-- leave their file behind for the cleanup job.
CREATE TABLE attachments (
    id           INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused: texts reference it
    project_id   INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    task_id      INTEGER REFERENCES tasks(id) ON DELETE CASCADE,
    filename     TEXT NOT NULL,
    stored_name  TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL,
    size         INTEGER NOT NULL,
    uploader_id  INTEGER NOT NULL REFERENCES users(id),
    created_at   TEXT NOT NULL
);
CREATE INDEX attachments_task ON attachments(task_id) WHERE task_id IS NOT NULL;
CREATE INDEX attachments_project ON attachments(project_id);

CREATE TABLE shopping_items (
    id               INTEGER PRIMARY KEY,
    task_id          INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    url              TEXT,
    vendor           TEXT,
    quantity         INTEGER NOT NULL DEFAULT 1 CHECK (quantity >= 1),
    unit_price_cents INTEGER CHECK (unit_price_cents IS NULL OR unit_price_cents >= 0),
    state            TEXT NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'ordered', 'bought')),
    note             TEXT,
    position         REAL NOT NULL,
    created_by       INTEGER NOT NULL REFERENCES users(id),
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    bought_at        TEXT
);
CREATE INDEX shopping_items_task ON shopping_items(task_id, position);

CREATE TABLE decisions (
    id               INTEGER PRIMARY KEY,
    task_id          INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    question         TEXT NOT NULL,
    context          TEXT,
    state            TEXT NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'decided')),
    chosen_option_id INTEGER REFERENCES decision_options(id) ON DELETE SET NULL,
    rationale        TEXT,
    decided_by       INTEGER REFERENCES users(id) ON DELETE SET NULL,
    decided_at       TEXT,
    created_by       INTEGER NOT NULL REFERENCES users(id),
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);
CREATE INDEX decisions_task ON decisions(task_id, state);

CREATE TABLE decision_options (
    id          INTEGER PRIMARY KEY,
    decision_id INTEGER NOT NULL REFERENCES decisions(id) ON DELETE CASCADE,
    title       TEXT NOT NULL,
    description TEXT,
    position    REAL NOT NULL
);
CREATE INDEX decision_options_decision ON decision_options(decision_id, position);

-- Tradespeople and companies; shared by the whole instance.
CREATE TABLE contractors (
    id             INTEGER PRIMARY KEY,
    name           TEXT NOT NULL,
    trade          TEXT,
    contact_person TEXT,
    phone          TEXT,
    email          TEXT,
    website        TEXT,
    address        TEXT,
    note           TEXT,
    created_by     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);
CREATE INDEX contractors_name ON contractors(name COLLATE NOCASE);

CREATE TABLE commissions (
    id                INTEGER PRIMARY KEY,
    task_id           INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    -- no ON DELETE action: a contractor in use cannot be deleted (409)
    contractor_id     INTEGER REFERENCES contractors(id),
    title             TEXT NOT NULL,
    state             TEXT NOT NULL DEFAULT 'planned'
                      CHECK (state IN ('planned', 'requested', 'quoted', 'commissioned', 'done', 'rejected')),
    quote_cents       INTEGER CHECK (quote_cents IS NULL OR quote_cents >= 0),
    final_cents       INTEGER CHECK (final_cents IS NULL OR final_cents >= 0),
    paid              INTEGER NOT NULL DEFAULT 0 CHECK (paid IN (0, 1)),
    paid_at           TEXT,
    appointment_start TEXT,                  -- dates, YYYY-MM-DD
    appointment_end   TEXT,
    note              TEXT,
    position          REAL NOT NULL,
    created_by        INTEGER NOT NULL REFERENCES users(id),
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);
CREATE INDEX commissions_task ON commissions(task_id, position);
CREATE INDEX commissions_contractor ON commissions(contractor_id) WHERE contractor_id IS NOT NULL;

CREATE TABLE notifications (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('assigned', 'commented', 'unblocked', 'mentioned')),
    task_id    INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    actor_id   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    read_at    TEXT,                         -- NULL: unread
    created_at TEXT NOT NULL
);
CREATE INDEX notifications_user ON notifications(user_id, id);
CREATE INDEX notifications_unread ON notifications(user_id) WHERE read_at IS NULL;
CREATE INDEX notifications_task ON notifications(task_id);

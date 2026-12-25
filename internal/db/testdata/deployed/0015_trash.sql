-- The trash (item 103). A deleted task leaves its tables, so no query has to know about it, and waits here
-- with everything on it for up to 30 days. `data` is JSON: the rows of the task, its subtasks and all that
-- belongs to them, column by column as they were, and what they had to do with other tasks (store/trash.go).
-- What is shown in the list has columns of its own. A project takes its trash with it.
--
-- For later migrations: a column added to one of those tables is missing in what lies here and gets its default
-- when the task is restored, and one that was dropped is ignored. If the meaning of a column changes, `data` has
-- to be converted too, or the trash emptied.
CREATE TABLE trash (
    task_id      INTEGER PRIMARY KEY,             -- the id the task had and gets back
    project_id   INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    number       INTEGER NOT NULL,
    title        TEXT    NOT NULL,
    parent_title TEXT,                            -- of a subtask
    subtasks     INTEGER NOT NULL,                -- how many went with it
    deleted_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    deleted_at   TEXT    NOT NULL,
    data         TEXT    NOT NULL
);
CREATE INDEX trash_project ON trash(project_id, deleted_at);

-- A restored row gets its old id back, so an id may not have gone to something else meanwhile. SQLite gives the
-- highest one away again once its row is deleted. These are the highest ids that were ever deleted; a new row
-- gets one above them (store.newID).
CREATE TABLE last_ids (
    name TEXT PRIMARY KEY,                        -- of the table
    id   INTEGER NOT NULL
) WITHOUT ROWID;
INSERT INTO last_ids (name, id) VALUES
    ('tasks', 0), ('comments', 0), ('activity', 0), ('shopping_items', 0), ('decisions', 0), ('decision_options', 0),
    ('commissions', 0), ('commission_payments', 0), ('notifications', 0);

CREATE TRIGGER tasks_last_id AFTER DELETE ON tasks
BEGIN UPDATE last_ids SET id = OLD.id WHERE name = 'tasks' AND id < OLD.id; END;
CREATE TRIGGER comments_last_id AFTER DELETE ON comments
BEGIN UPDATE last_ids SET id = OLD.id WHERE name = 'comments' AND id < OLD.id; END;
CREATE TRIGGER activity_last_id AFTER DELETE ON activity
BEGIN UPDATE last_ids SET id = OLD.id WHERE name = 'activity' AND id < OLD.id; END;
CREATE TRIGGER shopping_items_last_id AFTER DELETE ON shopping_items
BEGIN UPDATE last_ids SET id = OLD.id WHERE name = 'shopping_items' AND id < OLD.id; END;
CREATE TRIGGER decisions_last_id AFTER DELETE ON decisions
BEGIN UPDATE last_ids SET id = OLD.id WHERE name = 'decisions' AND id < OLD.id; END;
CREATE TRIGGER decision_options_last_id AFTER DELETE ON decision_options
BEGIN UPDATE last_ids SET id = OLD.id WHERE name = 'decision_options' AND id < OLD.id; END;
CREATE TRIGGER commissions_last_id AFTER DELETE ON commissions
BEGIN UPDATE last_ids SET id = OLD.id WHERE name = 'commissions' AND id < OLD.id; END;
CREATE TRIGGER commission_payments_last_id AFTER DELETE ON commission_payments
BEGIN UPDATE last_ids SET id = OLD.id WHERE name = 'commission_payments' AND id < OLD.id; END;
CREATE TRIGGER notifications_last_id AFTER DELETE ON notifications
BEGIN UPDATE last_ids SET id = OLD.id WHERE name = 'notifications' AND id < OLD.id; END;

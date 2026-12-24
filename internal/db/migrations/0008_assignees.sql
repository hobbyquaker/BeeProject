-- Several assignees per task, and a project's colour (items 79 and 82, D-39 to D-41).

-- Who does a task, in the order they were assigned; position counts from 0.
CREATE TABLE task_assignees (
    task_id  INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    position INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (task_id, user_id)
) WITHOUT ROWID;
CREATE INDEX task_assignees_user ON task_assignees(user_id);

INSERT INTO task_assignees (task_id, user_id, position)
SELECT id, assignee_id, 0 FROM tasks WHERE assignee_id IS NOT NULL;

-- The old column goes, so that there is one place that knows.
DROP INDEX tasks_assignee;
ALTER TABLE tasks DROP COLUMN assignee_id;

-- The log says who was assigned before and after as lists of names, like the new rows.
UPDATE activity SET data = json_set(data,
    '$.from', CASE WHEN json_extract(data, '$.from') IS NULL THEN json('[]') ELSE json_array(json_extract(data, '$.from')) END,
    '$.to',   CASE WHEN json_extract(data, '$.to')   IS NULL THEN json('[]') ELSE json_array(json_extract(data, '$.to'))   END)
WHERE kind = 'assignee_changed' AND json_valid(data);

-- 0: at most one person per task. It stops new assignments only; nobody is unassigned by it.
ALTER TABLE projects ADD COLUMN multiple_assignees INTEGER NOT NULL DEFAULT 1 CHECK (multiple_assignees IN (0, 1));
-- A key of the interface's palette, not a colour value; NULL: not chosen, the interface picks one.
ALTER TABLE projects ADD COLUMN color TEXT;

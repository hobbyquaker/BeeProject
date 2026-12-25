-- A task can wait for a decision as a whole (item 94): until it is taken, whatever is chosen. Unlike with
-- an option (0009) the choice never makes the task "not needed". The decision may be on the task itself.
CREATE TABLE task_decision_dependencies (
    task_id     INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    decision_id INTEGER NOT NULL REFERENCES decisions(id) ON DELETE CASCADE,
    created_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at  TEXT    NOT NULL,
    PRIMARY KEY (task_id, decision_id)
) WITHOUT ROWID;
CREATE INDEX task_decision_dependencies_decision ON task_decision_dependencies(decision_id);

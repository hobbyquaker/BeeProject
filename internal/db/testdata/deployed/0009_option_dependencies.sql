-- A task can depend on an option of a decision (item 90, D-46): it is only needed if that option is chosen.
-- Several options of the same decision mean "one of these"; options of different decisions must all be chosen.
-- Whether a task waits, is free or is not needed is worked out when it is read, never stored.
CREATE TABLE task_option_dependencies (
    task_id    INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    option_id  INTEGER NOT NULL REFERENCES decision_options(id) ON DELETE CASCADE,
    created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (task_id, option_id)
) WITHOUT ROWID;
CREATE INDEX task_option_dependencies_option ON task_option_dependencies(option_id);

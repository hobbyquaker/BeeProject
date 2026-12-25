-- A task can repeat (item 98): when it is done, the next one is made. The repetition is on the current task only: it
-- moves on to the next one, so of a chain of tasks at most the last one has repeat_every.
ALTER TABLE tasks ADD COLUMN repeat_every TEXT
    CHECK (repeat_every IN ('week', '2_weeks', 'month', '3_months', '6_months', 'year')); -- NULL: never
-- The day of the month that is meant where the month was too short for it: the 31st, on 28 February.
ALTER TABLE tasks ADD COLUMN repeat_day INTEGER CHECK (repeat_day BETWEEN 29 AND 31);
-- The done task this one follows.
ALTER TABLE tasks ADD COLUMN repeat_of INTEGER REFERENCES tasks(id) ON DELETE SET NULL;
CREATE INDEX tasks_repeat_of ON tasks(repeat_of) WHERE repeat_of IS NOT NULL;

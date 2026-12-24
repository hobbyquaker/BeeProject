-- Payments of commissions (item 39), and since when a commission is in its state (item 38).

CREATE TABLE commission_payments (
    id            INTEGER PRIMARY KEY,
    commission_id INTEGER NOT NULL REFERENCES commissions(id) ON DELETE CASCADE,
    amount_cents  INTEGER NOT NULL CHECK (amount_cents >= 0),   -- 0: settled without a known price
    date          TEXT NOT NULL,             -- YYYY-MM-DD
    note          TEXT,
    created_at    TEXT NOT NULL
);
CREATE INDEX commission_payments_commission ON commission_payments(commission_id, date, id);

-- Whatever was paid stays paid: one payment of the whole amount.
INSERT INTO commission_payments (commission_id, amount_cents, date, created_at)
SELECT id, coalesce(final_cents, quote_cents, 0), substr(coalesce(paid_at, updated_at), 1, 10), coalesce(paid_at, updated_at)
FROM commissions WHERE paid = 1 ORDER BY paid_at, id;

-- "Paid" now follows from the payments.
ALTER TABLE commissions DROP COLUMN paid;
ALTER TABLE commissions DROP COLUMN paid_at;

-- The default is only there because ADD COLUMN wants one; the server always sets a value.
ALTER TABLE commissions ADD COLUMN state_since TEXT NOT NULL DEFAULT '';
UPDATE commissions SET state_since = updated_at;

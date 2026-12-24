-- A decision option can carry a price (item 41), in the project's currency. NULL: no price known, which is not "free".
ALTER TABLE decision_options ADD COLUMN price_cents INTEGER CHECK (price_cents >= 0);

-- The time of day of an appointment with a service provider (item 107), HH:MM as on the clock where the work is done;
-- no time zone. Both are optional: NULL is what there was before, whole days. The first belongs to appointment_start,
-- the second, which needs the first, to the last day. A booking in the trash that has neither gets NULL when it is restored.
ALTER TABLE commissions ADD COLUMN appointment_start_time TEXT;
ALTER TABLE commissions ADD COLUMN appointment_end_time TEXT;

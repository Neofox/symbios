-- 0002_world_log: the Postgres world log (W1, Task 7; D1).
-- first_seq is the seq of the first event a command's admission produced. It
-- is NULL on a row first stored by an update (the log never held the command's
-- admission), which keeps that row out of restart replay. Restart replays the
-- admissions after a checkpoint's cursor in first_seq order.
ALTER TABLE commands ADD COLUMN first_seq bigint;
CREATE INDEX commands_admissions ON commands (world_id, first_seq);

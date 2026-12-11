-- 0006_schedule_sets.sql - schedule sets + recurring events
-- (PLAN-calendar-schedule-sets.md). A set is a dated container (semester,
-- work schedule); member events carry the recurrence rule. Recurrences are
-- expanded on read, so no occurrence rows are stored.

CREATE TABLE schedule_sets (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    starts_on   TEXT NOT NULL,
    ends_on     TEXT NOT NULL,
    color_token INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    deleted_at  TEXT
);

CREATE INDEX schedule_sets_deleted_at_idx ON schedule_sets (deleted_at);

-- Recurrence fields live on the event (the "master"); NULL recur_freq
-- means a singular event. recur_days is a comma list: ISO weekdays 1..7
-- for weekly, days-of-month 1..31 for monthly. master_event_id links a
-- detached exception back to the series it replaces for one date.
ALTER TABLE events ADD COLUMN schedule_set_id TEXT REFERENCES schedule_sets (id) ON DELETE SET NULL;
ALTER TABLE events ADD COLUMN recur_freq TEXT;
ALTER TABLE events ADD COLUMN recur_interval INTEGER NOT NULL DEFAULT 1;
ALTER TABLE events ADD COLUMN recur_days TEXT;
ALTER TABLE events ADD COLUMN recur_start_time TEXT;
ALTER TABLE events ADD COLUMN recur_end_time TEXT;
ALTER TABLE events ADD COLUMN master_event_id TEXT REFERENCES events (id) ON DELETE SET NULL;

CREATE INDEX events_schedule_set_id_idx ON events (schedule_set_id);

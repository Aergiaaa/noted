-- name: ListEventsForRange :many
-- One read for the grid: non-recurring rows overlapping [from, to] plus
-- every recurring master (its anchor may sit outside the range; expansion
-- happens in the service). Soft-deleted rows stay invisible (0004).
SELECT *
FROM events
WHERE deleted_at IS NULL
  AND (
    (recur_freq IS NULL AND starts_at < sqlc.arg(to_time) AND ends_at > sqlc.arg(from_time))
    OR recur_freq IS NOT NULL
  )
ORDER BY starts_at;

-- name: GetEvent :one
SELECT *
FROM events
WHERE id = ?
  AND deleted_at IS NULL;

-- name: ListEventsByScheduleSet :many
-- GET /api/schedule-sets/:id lists every live member: recurring masters,
-- singular events, and detached exceptions.
SELECT *
FROM events
WHERE schedule_set_id = ?
  AND deleted_at IS NULL
ORDER BY starts_at, id;

-- name: CreateEvent :one
INSERT INTO events (
    id, title, starts_at, ends_at, description, note_id,
    schedule_set_id, recur_freq, recur_interval, recur_days,
    recur_start_time, recur_end_time, master_event_id,
    created_at, updated_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateEvent :one
-- Full-column update: the service reads, merges the PATCH, and writes back.
UPDATE events
SET title           = ?,
    starts_at       = ?,
    ends_at         = ?,
    description     = ?,
    note_id         = ?,
    schedule_set_id = ?,
    recur_freq      = ?,
    recur_interval  = ?,
    recur_days      = ?,
    recur_start_time = ?,
    recur_end_time   = ?,
    master_event_id  = ?,
    updated_at       = ?
WHERE id = ?
RETURNING *;

-- name: SoftDeleteEvent :exec
-- DELETE /api/events stamps deleted_at; links stay intact so Undo and a
-- later purge keep ON DELETE SET NULL semantics (DATABASE.md).
UPDATE events
SET deleted_at = sqlc.arg(deleted_at)
WHERE id = sqlc.arg(id)
  AND deleted_at IS NULL;

-- name: RestoreEvent :one
-- Clears deleted_at; a live row is a successful no-op, a missing id is
-- no rows at all (ErrNotFound).
UPDATE events
SET deleted_at = NULL
WHERE id = ?
RETURNING *;

-- name: ListDeletedEvents :many
-- GET /api/events?trash=1, newest first.
SELECT *
FROM events
WHERE deleted_at IS NOT NULL
ORDER BY deleted_at DESC, id;

-- name: PurgeEventsDeletedBefore :execrows
-- The only real DELETE: rows past the retention window (30d, DOMAIN.md).
DELETE
FROM events
WHERE deleted_at IS NOT NULL
  AND deleted_at < sqlc.arg(cutoff);

-- name: ListScheduleSets :many
-- Live sets only, in calendar order (the detail page links each row).
SELECT *
FROM schedule_sets
WHERE deleted_at IS NULL
ORDER BY starts_on, name;

-- name: GetScheduleSet :one
SELECT *
FROM schedule_sets
WHERE id = ?
  AND deleted_at IS NULL;

-- name: CreateScheduleSet :one
INSERT INTO schedule_sets (id, name, starts_on, ends_on, color_token, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateScheduleSet :one
-- Full-column update: the service reads, merges the PATCH, writes back.
UPDATE schedule_sets
SET name        = ?,
    starts_on   = ?,
    ends_on     = ?,
    color_token = ?,
    updated_at  = ?
WHERE id = ?
RETURNING *;

-- name: SoftDeleteScheduleSet :exec
-- DELETE stamps deleted_at; members keep schedule_set_id and stay hidden
-- from the grid until purge (PLAN-calendar-schedule-sets.md).
UPDATE schedule_sets
SET deleted_at = sqlc.arg(deleted_at)
WHERE id = sqlc.arg(id)
  AND deleted_at IS NULL;

-- name: RestoreScheduleSet :one
-- Clears deleted_at; a live row is a successful no-op, a missing id is
-- no rows at all (ErrNotFound).
UPDATE schedule_sets
SET deleted_at = NULL
WHERE id = ?
RETURNING *;

-- name: PurgeScheduleSetsDeletedBefore :execrows
-- The only real DELETE: rows past the retention window (30d, DOMAIN.md).
-- ON DELETE SET NULL detaches member events, so they survive as singular.
DELETE
FROM schedule_sets
WHERE deleted_at IS NOT NULL
  AND deleted_at < sqlc.arg(cutoff);

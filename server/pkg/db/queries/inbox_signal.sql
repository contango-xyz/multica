-- Smart inbox signals (contango, docs/contango/SMART-INBOX.md). A signal is an
-- inbox_item of type 'signal' whose details carry the feeder's key. At most
-- one unresolved signal exists per (workspace, recipient, key)
-- (idx_inbox_item_signal_key); resolving stamps details.resolved_at. A new
-- signal is written through inbox.Deliver (CreateInboxItem), like every other
-- inbox row; a concurrent insert of the same key fails on that index and the
-- caller retries as an update.

-- name: GetLiveInboxSignalForUpdate :one
SELECT * FROM inbox_item
WHERE workspace_id = $1
  AND recipient_type = 'member'
  AND recipient_id = $2
  AND type = 'signal'
  AND details->>'key' = sqlc.arg(signal_key)::text
  AND (details->>'resolved_at') IS NULL
FOR UPDATE;

-- name: UpdateInboxSignal :one
-- A re-raise brings the signal back to the top of the inbox: unread, not
-- archived, created_at now. A plain update leaves those as the user left them.
-- A snooze on the row stays: the issue comes back when its snooze ends.
UPDATE inbox_item SET
    severity = $2,
    issue_id = $3,
    title = $4,
    body = $5,
    details = $6,
    actor_type = 'system',
    actor_id = NULL,
    read = CASE WHEN sqlc.arg(reraise)::bool THEN false ELSE read END,
    archived = CASE WHEN sqlc.arg(reraise)::bool THEN false ELSE archived END,
    created_at = CASE WHEN sqlc.arg(reraise)::bool THEN now() ELSE created_at END
WHERE id = $1
RETURNING *;

-- name: ResolveInboxSignal :one
-- Archiving ends a snooze, as on every upstream archive path.
UPDATE inbox_item SET
    archived = true,
    snoozed_until = NULL, snoozed_at = NULL, returned_at = NULL,
    details = details || jsonb_build_object('resolved_at', now())
WHERE workspace_id = $1
  AND recipient_type = 'member'
  AND recipient_id = $2
  AND type = 'signal'
  AND details->>'key' = sqlc.arg(signal_key)::text
  AND (details->>'resolved_at') IS NULL
RETURNING *;

-- name: ArchiveInboxRelatedToSignal :execrows
-- With resolve's archive_related: the recipient's other entries on the
-- signal's issue (the mentions that carried the ask), up to now. Later
-- entries are a new conversation and stay.
UPDATE inbox_item SET archived = true, snoozed_until = NULL, snoozed_at = NULL, returned_at = NULL
WHERE workspace_id = $1
  AND recipient_type = 'member'
  AND recipient_id = $2
  AND issue_id = sqlc.arg(issue_id)::uuid
  AND type <> 'signal'
  AND archived = false
  AND created_at <= now();

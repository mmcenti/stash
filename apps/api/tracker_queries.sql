-- name: ActiveTracker :one
SELECT trackers.* FROM trackers JOIN tracker_members ON tracker_members.tracker_id = trackers.id
WHERE tracker_members.user_id = ? ORDER BY tracker_members.joined_at DESC, tracker_members.rowid DESC LIMIT 1;
-- name: TrackerByInvite :one
SELECT * FROM trackers WHERE invite_token = ?;
-- name: AddTracker :one
INSERT INTO trackers (id, invite_token) VALUES (?, ?) RETURNING *;
-- name: JoinTracker :exec
INSERT INTO tracker_members (tracker_id, user_id, joined_at) VALUES (?, ?, ?)
ON CONFLICT (tracker_id, user_id) DO UPDATE SET joined_at = excluded.joined_at;
-- name: DeleteUnusedTracker :exec
DELETE FROM trackers WHERE id = ?
AND NOT EXISTS (SELECT 1 FROM tracker_recipients WHERE tracker_recipients.tracker_id = trackers.id)
AND (SELECT count(*) FROM tracker_members WHERE tracker_members.tracker_id = trackers.id) = 1;
-- name: TrackerHasMember :one
SELECT EXISTS (SELECT 1 FROM tracker_members WHERE tracker_id = sqlc.arg(tracker_id) AND user_id = sqlc.arg(user_id));
-- name: TrackerMembers :many
SELECT users.id, users.name FROM tracker_members JOIN users ON users.id = tracker_members.user_id
WHERE tracker_members.tracker_id = ? ORDER BY users.name COLLATE NOCASE, users.id;

-- name: TrackerRecipients :many
SELECT * FROM tracker_recipients WHERE tracker_id = ? ORDER BY name COLLATE NOCASE, id;
-- name: TrackerRecipient :one
SELECT * FROM tracker_recipients WHERE tracker_id = ? AND id = ?;
-- name: AddTrackerRecipient :one
INSERT INTO tracker_recipients (id, tracker_id, name, lead_user_id, budget_cents, notes)
VALUES (?, ?, ?, ?, ?, ?) RETURNING *;
-- name: UpdateTrackerRecipient :one
UPDATE tracker_recipients SET name = sqlc.arg(name), lead_user_id = sqlc.narg(lead_user_id),
budget_cents = sqlc.narg(budget_cents), notes = sqlc.narg(notes)
WHERE tracker_id = sqlc.arg(tracker_id) AND id = sqlc.arg(id) RETURNING *;
-- name: DeleteTrackerRecipient :execrows
DELETE FROM tracker_recipients WHERE tracker_id = ? AND id = ?;

-- name: TrackerItems :many
SELECT * FROM tracker_items WHERE tracker_id = ? ORDER BY created_at, id;
-- name: TrackerItem :one
SELECT * FROM tracker_items WHERE tracker_id = ? AND id = ?;
-- name: AddTrackerItem :one
INSERT INTO tracker_items (id, recipient_id, tracker_id, title, url, store, order_number, price_cents, status, stash_item_id, purchased_by_user_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;
-- name: UpdateTrackerItem :one
UPDATE tracker_items SET title = sqlc.arg(title), url = sqlc.narg(url), status = sqlc.arg(status),
store = sqlc.narg(store), order_number = sqlc.narg(order_number), price_cents = sqlc.narg(price_cents)
WHERE tracker_id = sqlc.arg(tracker_id) AND id = sqlc.arg(id) RETURNING *;
-- name: DeleteTrackerItem :execrows
DELETE FROM tracker_items WHERE tracker_id = ? AND id = ?;
-- name: RecipientTrackerItems :many
SELECT * FROM tracker_items WHERE tracker_id = ? AND recipient_id = ? ORDER BY created_at, id;

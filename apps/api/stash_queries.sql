-- name: AddUser :execrows
INSERT INTO users (id, email, name) VALUES (?, ?, ?) ON CONFLICT(email) DO NOTHING;
-- name: UserByEmail :one
SELECT * FROM users WHERE email = ?;
-- name: UserByID :one
SELECT * FROM users WHERE id = ?;
-- name: UpdateProfile :one
UPDATE users SET name = COALESCE(sqlc.narg(name), name),
default_theme = COALESCE(sqlc.narg(default_theme), default_theme)
WHERE id = sqlc.arg(id) RETURNING *;

-- name: AddMagicToken :execrows
INSERT INTO magic_tokens (token_hash, user_id, expires_at)
SELECT CAST(sqlc.arg(token_hash) AS TEXT), sqlc.arg(user_id), datetime(CAST(sqlc.arg(expires_unix) AS INTEGER), 'unixepoch')
WHERE (SELECT count(*) FROM magic_tokens WHERE magic_tokens.user_id = sqlc.arg(user_id)) < 5;
-- name: ConsumeMagicToken :one
UPDATE magic_tokens SET used_at = CURRENT_TIMESTAMP
WHERE token_hash = ? AND used_at IS NULL AND expires_at > CURRENT_TIMESTAMP
RETURNING user_id;
-- name: PruneMagicTokens :exec
DELETE FROM magic_tokens WHERE expires_at <= CURRENT_TIMESTAMP;
-- name: DeleteMagicToken :exec
DELETE FROM magic_tokens WHERE token_hash = ?;

-- name: Wishlists :many
SELECT * FROM wishlists WHERE wishlists.user_id = ? ORDER BY created_at DESC, id;
-- name: OwnedWishlist :one
SELECT * FROM wishlists WHERE id = ? AND user_id = ?;
-- name: PublicWishlist :one
SELECT * FROM wishlists WHERE wishlists.share_slug = ?;
-- name: AddWishlist :one
INSERT INTO wishlists (id, user_id, title, description, share_slug)
VALUES (?, ?, ?, ?, ?) RETURNING *;
-- name: UpdateWishlist :one
UPDATE wishlists SET title = ?, description = ?, show_purchased_status = ?,
reveal_buyer_details = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND user_id = ? RETURNING *;
-- name: RotateWishlist :one
UPDATE wishlists SET share_slug = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND user_id = ? RETURNING *;
-- name: DeleteWishlist :execrows
DELETE FROM wishlists WHERE id = ? AND user_id = ?;

-- name: OwnerItems :many
SELECT * FROM items WHERE wishlist_id = ?
ORDER BY is_favorite DESC, sort_order ASC, created_at DESC, id;
-- name: PublicItems :many
SELECT * FROM items WHERE wishlist_id = ? AND is_private = FALSE
ORDER BY is_purchased ASC, is_favorite DESC, sort_order ASC, created_at DESC, id;
-- name: OwnedItem :one
SELECT items.* FROM items JOIN wishlists ON items.wishlist_id = wishlists.id
WHERE items.id = sqlc.arg(item_id) AND wishlists.user_id = sqlc.arg(user_id);
-- name: AddItem :one
INSERT INTO items (id, wishlist_id, title, url, image_url, price_cents, notes, tags, is_favorite, sort_order, is_private)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;
-- name: UpdateItem :one
UPDATE items SET title = sqlc.arg(title), url = sqlc.narg(url), image_url = sqlc.narg(image_url),
price_cents = sqlc.narg(price_cents), notes = sqlc.narg(notes), tags = sqlc.narg(tags),
is_favorite = sqlc.arg(is_favorite), sort_order = sqlc.arg(sort_order), is_private = sqlc.arg(is_private),
updated_at = CURRENT_TIMESTAMP
WHERE items.id = sqlc.arg(id) AND items.wishlist_id IN (SELECT wishlists.id FROM wishlists WHERE wishlists.user_id = sqlc.arg(owner_id)) RETURNING *;
-- name: DeleteItem :execrows
DELETE FROM items WHERE items.id = sqlc.arg(id) AND items.wishlist_id IN (SELECT wishlists.id FROM wishlists WHERE wishlists.user_id = sqlc.arg(owner_id))
AND (sqlc.arg(force_delete) = 1 OR is_purchased = FALSE OR wishlist_id IN (
    SELECT wishlists.id FROM wishlists WHERE wishlists.show_purchased_status = TRUE
));
-- name: PublicItem :one
SELECT items.* FROM items JOIN wishlists ON items.wishlist_id = wishlists.id
WHERE items.id = sqlc.arg(item_id) AND wishlists.share_slug = sqlc.arg(share_slug) AND items.is_private = FALSE;
-- name: ClaimItem :execrows
UPDATE items SET is_purchased = TRUE, buyer_name = sqlc.narg(buyer_name),
store_name = CASE WHEN sqlc.arg(set_store) = 1 THEN sqlc.narg(new_store) ELSE store_name END,
order_number = CASE WHEN sqlc.arg(set_order) = 1 THEN sqlc.narg(new_order) ELSE order_number END,
buyer_token = sqlc.arg(token), purchased_at = COALESCE(purchased_at, CURRENT_TIMESTAMP),
updated_at = CURRENT_TIMESTAMP
WHERE items.id = sqlc.arg(id) AND items.wishlist_id IN (SELECT wishlists.id FROM wishlists WHERE wishlists.share_slug = sqlc.arg(slug))
AND is_private = FALSE AND (is_purchased = FALSE OR buyer_token = sqlc.arg(token));
-- name: UnclaimItem :execrows
UPDATE items SET is_purchased = FALSE, buyer_name = NULL, store_name = NULL, order_number = NULL,
buyer_token = NULL, purchased_at = NULL, updated_at = CURRENT_TIMESTAMP
WHERE items.id = sqlc.arg(id) AND items.wishlist_id IN (SELECT wishlists.id FROM wishlists WHERE wishlists.share_slug = sqlc.arg(slug))
AND is_private = FALSE AND is_purchased = TRUE AND (sqlc.arg(confirm_override) = 1 OR buyer_token = sqlc.arg(token));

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
INSERT INTO magic_tokens (token_hash, user_id, expires_at, redirect_path)
SELECT CAST(sqlc.arg(token_hash) AS TEXT), sqlc.arg(user_id), datetime(CAST(sqlc.arg(expires_unix) AS INTEGER), 'unixepoch'), sqlc.narg(redirect_path)
WHERE (SELECT count(*) FROM magic_tokens WHERE magic_tokens.user_id = sqlc.arg(user_id)) < 5;
-- name: ConsumeMagicToken :one
UPDATE magic_tokens SET used_at = CURRENT_TIMESTAMP
WHERE token_hash = ? AND used_at IS NULL AND expires_at > CURRENT_TIMESTAMP
RETURNING user_id, redirect_path;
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
SELECT * FROM items WHERE wishlist_id = ? AND deleted_at IS NULL
ORDER BY is_favorite DESC, sort_order ASC, created_at DESC, id;
-- name: PublicItems :many
SELECT * FROM items WHERE wishlist_id = ? AND deleted_at IS NULL AND is_private = FALSE
ORDER BY is_favorite DESC, sort_order ASC, created_at DESC, id;
-- name: OwnedItem :one
SELECT items.* FROM items JOIN wishlists ON items.wishlist_id = wishlists.id
WHERE items.id = sqlc.arg(item_id) AND wishlists.user_id = sqlc.arg(user_id) AND items.deleted_at IS NULL;
-- name: AddItem :one
INSERT INTO items (id, wishlist_id, title, url, image_url, price_cents, notes, tags, is_favorite, sort_order, is_private, quantity)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;
-- name: UpdateItem :one
UPDATE items SET title = sqlc.arg(title), url = sqlc.narg(url), image_url = sqlc.narg(image_url),
price_cents = sqlc.narg(price_cents), notes = sqlc.narg(notes), tags = sqlc.narg(tags),
is_favorite = sqlc.arg(is_favorite), sort_order = sqlc.arg(sort_order), is_private = sqlc.arg(is_private),
quantity = sqlc.arg(quantity), updated_at = CURRENT_TIMESTAMP
WHERE items.id = sqlc.arg(id) AND items.deleted_at IS NULL AND items.wishlist_id IN (SELECT wishlists.id FROM wishlists WHERE wishlists.user_id = sqlc.arg(owner_id)) RETURNING *;
-- name: DeleteItem :execrows
UPDATE items SET deleted_at = CURRENT_TIMESTAMP
WHERE items.id = sqlc.arg(id) AND items.deleted_at IS NULL
AND items.wishlist_id IN (SELECT wishlists.id FROM wishlists WHERE wishlists.user_id = sqlc.arg(owner_id))
AND (sqlc.arg(force_delete) = 1 OR NOT EXISTS (SELECT 1 FROM purchases WHERE purchases.item_id = items.id)
    OR wishlist_id IN (SELECT wishlists.id FROM wishlists WHERE wishlists.show_purchased_status = TRUE));
-- name: RestoreItem :execrows
UPDATE items SET deleted_at = NULL
WHERE items.id = sqlc.arg(id) AND items.deleted_at > datetime('now', '-10 minutes')
AND items.wishlist_id IN (SELECT wishlists.id FROM wishlists WHERE wishlists.user_id = sqlc.arg(owner_id));
-- name: PurgeDeletedItems :exec
DELETE FROM items WHERE deleted_at <= datetime('now', '-10 minutes');
-- name: PublicItem :one
SELECT items.* FROM items JOIN wishlists ON items.wishlist_id = wishlists.id
WHERE items.id = sqlc.arg(item_id) AND wishlists.share_slug = sqlc.arg(share_slug)
AND items.is_private = FALSE AND items.deleted_at IS NULL;

-- name: ListPurchases :many
SELECT purchases.* FROM purchases JOIN items ON purchases.item_id = items.id
WHERE items.wishlist_id = ? AND items.deleted_at IS NULL
ORDER BY purchases.purchased_at DESC, purchases.id;
-- name: ItemPurchases :many
SELECT * FROM purchases WHERE item_id = ?;
-- name: AddPurchase :exec
INSERT INTO purchases (id, item_id, quantity, buyer_token, buyer_name, store_name, order_number)
VALUES (?, ?, ?, ?, ?, ?, ?);
-- name: UpdatePurchase :exec
UPDATE purchases SET quantity = ?, buyer_name = ?, store_name = ?, order_number = ?, version = version + 1 WHERE id = ?;
-- name: DeletePurchase :exec
DELETE FROM purchases WHERE id = ?;

-- name: RecentlyDeletedItems :many
SELECT id, title, deleted_at FROM items
WHERE wishlist_id = ? AND deleted_at > datetime('now', '-10 minutes')
ORDER BY deleted_at DESC, id;

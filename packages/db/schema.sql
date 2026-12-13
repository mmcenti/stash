CREATE TABLE users (
    id TEXT PRIMARY KEY NOT NULL,
    email TEXT UNIQUE NOT NULL,
    name TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    default_theme TEXT NOT NULL DEFAULT 'system' CHECK (default_theme IN ('system', 'light', 'dark')),
    last_sign_in_at DATETIME
);

CREATE TABLE magic_tokens (
    token_hash TEXT PRIMARY KEY NOT NULL,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at DATETIME NOT NULL,
    used_at DATETIME
);
CREATE INDEX magic_tokens_expiry ON magic_tokens(expires_at);

CREATE TABLE wishlists (
    id TEXT PRIMARY KEY NOT NULL,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    description TEXT,
    share_slug TEXT UNIQUE NOT NULL,
    show_purchased_status BOOLEAN NOT NULL DEFAULT FALSE,
    reveal_buyer_details BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX wishlists_owner ON wishlists(user_id);

CREATE TABLE items (
    id TEXT PRIMARY KEY NOT NULL,
    wishlist_id TEXT NOT NULL REFERENCES wishlists(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    url TEXT,
    image_url TEXT,
    price_cents INTEGER CHECK (price_cents >= 0),
    notes TEXT,
    tags TEXT CHECK (tags IS NULL OR (json_valid(tags) AND json_type(tags) = 'array')),
    is_favorite BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    is_private BOOLEAN NOT NULL DEFAULT FALSE,
    quantity INTEGER NOT NULL DEFAULT 1 CHECK (quantity BETWEEN 1 AND 9999),
    deleted_at DATETIME
);
CREATE INDEX items_wishlist ON items(wishlist_id);

CREATE TABLE purchases (
    id TEXT PRIMARY KEY NOT NULL,
    item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    quantity INTEGER NOT NULL CHECK (quantity BETWEEN 1 AND 9999),
    buyer_token TEXT,
    buyer_name TEXT,
    store_name TEXT,
    order_number TEXT,
    purchased_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    version INTEGER NOT NULL DEFAULT 1,
    UNIQUE (item_id, buyer_token)
);

ALTER TABLE items ADD COLUMN quantity INTEGER NOT NULL DEFAULT 1 CHECK (quantity BETWEEN 1 AND 9999);
ALTER TABLE items ADD COLUMN deleted_at DATETIME;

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
INSERT INTO purchases (id, item_id, quantity, buyer_token, buyer_name, store_name, order_number, purchased_at)
SELECT id, id, 1, buyer_token, buyer_name, store_name, order_number, COALESCE(purchased_at, updated_at)
FROM items WHERE is_purchased = TRUE;

ALTER TABLE items DROP COLUMN is_purchased;
ALTER TABLE items DROP COLUMN buyer_name;
ALTER TABLE items DROP COLUMN store_name;
ALTER TABLE items DROP COLUMN order_number;
ALTER TABLE items DROP COLUMN buyer_token;
ALTER TABLE items DROP COLUMN purchased_at;

CREATE TABLE trackers (
    id TEXT PRIMARY KEY NOT NULL,
    invite_token TEXT UNIQUE NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE tracker_members (
    tracker_id TEXT NOT NULL REFERENCES trackers(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    joined_at DATETIME NOT NULL,
    PRIMARY KEY (tracker_id, user_id)
);
CREATE INDEX tracker_members_user ON tracker_members(user_id, joined_at DESC);

CREATE TABLE tracker_recipients (
    id TEXT PRIMARY KEY NOT NULL,
    tracker_id TEXT NOT NULL REFERENCES trackers(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    lead_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    budget_cents INTEGER CHECK (budget_cents >= 0),
    notes TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX tracker_recipients_tracker ON tracker_recipients(tracker_id);

CREATE TABLE tracker_items (
    id TEXT PRIMARY KEY NOT NULL,
    recipient_id TEXT NOT NULL REFERENCES tracker_recipients(id) ON DELETE CASCADE,
    tracker_id TEXT NOT NULL REFERENCES trackers(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    url TEXT,
    store TEXT,
    order_number TEXT,
    price_cents INTEGER CHECK (price_cents >= 0),
    status TEXT NOT NULL DEFAULT 'idea' CHECK (status IN ('idea', 'bought', 'wrapped')),
    stash_item_id TEXT REFERENCES items(id) ON DELETE SET NULL,
    purchased_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX tracker_items_tracker ON tracker_items(tracker_id);
CREATE INDEX tracker_items_recipient ON tracker_items(recipient_id);
CREATE INDEX tracker_items_stash_item ON tracker_items(stash_item_id);

ALTER TABLE magic_tokens ADD COLUMN redirect_path TEXT;

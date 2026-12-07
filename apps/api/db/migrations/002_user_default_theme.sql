ALTER TABLE users ADD COLUMN default_theme TEXT NOT NULL DEFAULT 'system'
    CHECK (default_theme IN ('system', 'light', 'dark'));

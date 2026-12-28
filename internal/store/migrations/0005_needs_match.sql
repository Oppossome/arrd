-- Set on a completed download with files that arrd can't tell the episodes
-- of: it waits for the user to match them instead of being imported.
ALTER TABLE downloads ADD COLUMN needs_match BOOLEAN NOT NULL DEFAULT 0 CHECK (needs_match IN (0, 1));

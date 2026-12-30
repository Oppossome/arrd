-- When to stop seeding an imported download, and how fast to upload.
-- 0 = no limit.
ALTER TABLE download_settings ADD COLUMN seed_ratio_limit REAL NOT NULL DEFAULT 0 CHECK (seed_ratio_limit >= 0);
ALTER TABLE download_settings ADD COLUMN seed_time_limit_hours INTEGER NOT NULL DEFAULT 0 CHECK (seed_time_limit_hours >= 0);
ALTER TABLE download_settings ADD COLUMN upload_limit_kb INTEGER NOT NULL DEFAULT 0 CHECK (upload_limit_kb >= 0);

-- What a download uploaded, and how long it was online with all its data,
-- since this was first counted. The engine forgets both when it restarts.
ALTER TABLE downloads ADD COLUMN uploaded_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE downloads ADD COLUMN seeded_seconds INTEGER NOT NULL DEFAULT 0;
-- A limit was reached: the download is not seeded again, even if the limits
-- are raised.
ALTER TABLE downloads ADD COLUMN seeding_stopped BOOLEAN NOT NULL DEFAULT 0 CHECK (seeding_stopped IN (0, 1));

-- Holds all that ListSeedingDownloads selects, which is read every few
-- seconds: the rows themselves are large because of their metainfo.
CREATE INDEX downloads_seeding ON downloads (info_hash, status, uploaded_bytes, seeded_seconds) WHERE seeding_stopped = 0;

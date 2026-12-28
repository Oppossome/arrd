-- Releases that turned out bad (stalled, or without a usable video), one row
-- per movie or episode they were downloaded for. Kept when the download is
-- removed, so automatic searches do not pick the same release again.
CREATE TABLE failed_releases (
    id            INTEGER PRIMARY KEY,
    info_hash     TEXT    NOT NULL,
    release_title TEXT    NOT NULL,
    indexer_id    INTEGER REFERENCES indexers (id) ON DELETE SET NULL,
    movie_id      INTEGER REFERENCES movies (id) ON DELETE CASCADE,
    episode_id    INTEGER REFERENCES episodes (id) ON DELETE CASCADE,
    -- The user's own release: a failure is theirs to resolve.
    own           BOOLEAN NOT NULL CHECK (own IN (0, 1)),
    reason        TEXT    NOT NULL,
    failed_at     TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    CHECK ((movie_id IS NULL) <> (episode_id IS NULL)),
    UNIQUE (info_hash, movie_id),
    UNIQUE (info_hash, episode_id)
);
CREATE INDEX failed_releases_movie ON failed_releases (movie_id);
CREATE INDEX failed_releases_episode ON failed_releases (episode_id);

-- How long a download has gone without progress. Time paused, offline or
-- with arrd stopped is not counted, which a timestamp could not express.
ALTER TABLE downloads ADD COLUMN idle_seconds INTEGER NOT NULL DEFAULT 0;

-- Importing replaces files the library already has: set for releases the
-- user picked or added, never for automatic grabs.
ALTER TABLE downloads ADD COLUMN replace_existing BOOLEAN NOT NULL DEFAULT 0 CHECK (replace_existing IN (0, 1));

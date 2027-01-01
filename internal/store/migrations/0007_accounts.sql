-- People who sign in. An admin can do everything; a requester can browse and
-- ask for titles. Ids are not reused: Seerr apps identify users by them.
CREATE TABLE users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT    NOT NULL UNIQUE COLLATE NOCASE CHECK (username <> ''),
    password_hash TEXT    NOT NULL, -- argon2id PHC string
    role          TEXT    NOT NULL CHECK (role IN ('admin', 'requester')),
    -- A requester whose requests need no approval.
    auto_approve  BOOLEAN NOT NULL DEFAULT 0 CHECK (auto_approve IN (0, 1)),
    created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- The admin password from before accounts becomes the user "admin".
INSERT INTO users (id, username, password_hash, role)
SELECT 1, 'admin', password_hash, 'admin' FROM app_settings;

ALTER TABLE app_settings DROP COLUMN password_hash;

-- Sessions belong to a user. Those from before are the admin's.
CREATE TABLE user_sessions (
    id_hash      TEXT PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    expires_at   TEXT NOT NULL,
    last_seen_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
INSERT INTO user_sessions (id_hash, user_id, created_at, expires_at, last_seen_at)
SELECT s.id_hash, u.id, s.created_at, s.expires_at, s.last_seen_at FROM sessions s CROSS JOIN users u;
DROP TABLE sessions;
ALTER TABLE user_sessions RENAME TO sessions;
CREATE INDEX sessions_expiry ON sessions (expires_at);

-- Who asked for what: one row per user, movie or season. A title that is
-- asked for is not in the library until approved, so the row carries what is
-- needed to show it.
CREATE TABLE requests (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    media_type  TEXT    NOT NULL CHECK (media_type IN ('movie', 'tv')),
    tmdb_id     INTEGER NOT NULL,
    season      INTEGER NOT NULL, -- -1 for a movie
    status      TEXT    NOT NULL CHECK (status IN ('pending', 'approved', 'declined')),
    title       TEXT    NOT NULL,
    year        INTEGER NOT NULL DEFAULT 0, -- 0 = unknown
    poster_path TEXT,
    created_at  TEXT    NOT NULL,
    UNIQUE (user_id, media_type, tmdb_id, season),
    CHECK ((media_type = 'movie') = (season = -1))
);
CREATE INDEX requests_title ON requests (media_type, tmdb_id);

-- TMDB's average user score, 0-10. NULL until read from TMDB; 0 = no votes.
ALTER TABLE movies ADD COLUMN rating REAL;
ALTER TABLE series ADD COLUMN rating REAL;

-- The day (YYYY-MM-DD) a movie can be watched at home, known or estimated;
-- NULL if TMDB has no dates. Before it, arrd does not search on its own.
ALTER TABLE movies ADD COLUMN available_from TEXT;
ALTER TABLE movies ADD COLUMN last_refreshed_at TEXT;

-- Size of file_path in bytes; NULL until known.
ALTER TABLE movies ADD COLUMN file_size INTEGER;
ALTER TABLE episodes ADD COLUMN file_size INTEGER;

-- name: ListMovies :many
SELECT * FROM movies ORDER BY title, year;

-- Monitored movies without a file that are out by @today and are not part of
-- an active download.
-- name: ListWantedMovies :many
SELECT * FROM movies
WHERE monitored = 1 AND file_path IS NULL
  AND (available_from IS NULL OR available_from <= CAST(@today AS TEXT))
  AND NOT EXISTS (
      SELECT 1 FROM download_items di
      JOIN downloads d ON d.id = di.download_id
      WHERE di.movie_id = movies.id AND d.status IN ('downloading', 'completed')
  )
ORDER BY added_at;

-- name: GetMovie :one
SELECT * FROM movies WHERE id = @id;

-- name: GetMovieByTMDBID :one
SELECT * FROM movies WHERE tmdb_id = @tmdb_id;

-- name: CreateMovie :one
INSERT INTO movies (tmdb_id, imdb_id, title, original_title, year, overview, poster_path, backdrop_path, root_folder_id, monitored, rating, available_from, last_refreshed_at)
VALUES (@tmdb_id, @imdb_id, @title, @original_title, @year, @overview, @poster_path, @backdrop_path, @root_folder_id, @monitored, @rating, @available_from,
        strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
RETURNING *;

-- name: UpdateMovieSettings :one
UPDATE movies SET monitored = @monitored, root_folder_id = @root_folder_id
WHERE id = @id
RETURNING *;

-- name: SetMovieFile :exec
UPDATE movies SET file_path = @file_path, file_quality = @file_quality, file_size = @file_size WHERE id = @id;

-- name: DeleteMovie :execrows
DELETE FROM movies WHERE id = @id;

-- name: CountMoviesInRootFolder :one
SELECT COUNT(*) FROM movies WHERE root_folder_id = @root_folder_id;

-- name: ListMoviesMissingBackdrop :many
SELECT * FROM movies WHERE backdrop_path = '' ORDER BY id;

-- name: SetMovieBackdrop :exec
UPDATE movies SET backdrop_path = @backdrop_path WHERE id = @id;

-- Movies whose rating and dates were last read before @before, or that are
-- still to come out, whose date may move.
-- name: ListMoviesToRefresh :many
SELECT * FROM movies
WHERE last_refreshed_at IS NULL OR last_refreshed_at < CAST(@before AS TEXT)
   OR (file_path IS NULL AND available_from > CAST(@today AS TEXT))
ORDER BY id;

-- name: UpdateMovieFacts :exec
UPDATE movies SET rating = @rating, available_from = @available_from,
    last_refreshed_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
WHERE id = @id;

-- name: ListMoviesMissingFileSize :many
SELECT * FROM movies WHERE file_path IS NOT NULL AND file_size IS NULL ORDER BY id;

-- name: SetMovieFileSize :exec
UPDATE movies SET file_size = @file_size WHERE id = @id;

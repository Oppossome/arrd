-- name: UpsertRequest :exec
INSERT INTO requests (user_id, media_type, tmdb_id, season, status, title, year, poster_path, created_at)
VALUES (@user_id, @media_type, @tmdb_id, @season, @status, @title, @year, @poster_path, @created_at)
ON CONFLICT (user_id, media_type, tmdb_id, season) DO UPDATE SET
    status = excluded.status, title = excluded.title, year = excluded.year,
    poster_path = excluded.poster_path, created_at = excluded.created_at;

-- name: ListRequests :many
SELECT sqlc.embed(requests), users.username FROM requests
JOIN users ON users.id = requests.user_id
ORDER BY requests.id;

-- name: SetPendingRequestStatus :exec
UPDATE requests SET status = @status
WHERE media_type = @media_type AND tmdb_id = @tmdb_id AND season = @season AND status = 'pending';

-- name: DeletePendingRequests :execrows
DELETE FROM requests
WHERE user_id = @user_id AND media_type = @media_type AND tmdb_id = @tmdb_id AND status = 'pending';

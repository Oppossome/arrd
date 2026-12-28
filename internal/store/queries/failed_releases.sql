-- name: ListFailedReleases :many
SELECT * FROM failed_releases ORDER BY id;

-- Forgets an earlier failure of the same release for the same item, so the
-- new one is recorded as the latest.
-- name: DeleteFailedRelease :exec
DELETE FROM failed_releases
WHERE info_hash = @info_hash AND (movie_id = @movie_id OR episode_id = @episode_id);

-- name: AddFailedRelease :exec
INSERT INTO failed_releases (info_hash, release_title, indexer_id, movie_id, episode_id, own, reason)
VALUES (@info_hash, @release_title, @indexer_id, @movie_id, @episode_id, @own, @reason);

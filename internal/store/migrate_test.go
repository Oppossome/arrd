package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"generic-arr-project/internal/store/db"
	"generic-arr-project/internal/testutil"
)

// v1Data is what a database created by the first release may hold: a
// movie download and a season-pack download with its expected episodes.
const v1Data = `
INSERT INTO root_folders (id, media_type, path) VALUES (1, 'movie', '/m'), (2, 'tv', '/t');
INSERT INTO movies (id, tmdb_id, title, root_folder_id) VALUES (10, 900001, 'The Glass Orchard', 1);
INSERT INTO series (id, tmdb_id, title, root_folder_id) VALUES (20, 800001, 'Harbor Watch', 2);
INSERT INTO episodes (id, series_id, season, episode) VALUES (31, 20, 1, 1), (32, 20, 1, 2);
INSERT INTO downloads (id, movie_id, info_hash, release_title, quality, magnet, incomplete_dir, complete_dir)
VALUES (1, 10, 'aaaa', 'The.Glass.Orchard.1999.1080p.BluRay.x264-GRP', 'Bluray-1080p', 'magnet:?a', '/i', '/c');
INSERT INTO downloads (id, series_id, info_hash, release_title, quality, magnet, incomplete_dir, complete_dir)
VALUES (2, 20, 'bbbb', 'Harbor.Watch.S01.1080p.WEB-DL.x264-QUILL', 'WEBDL-1080p', 'magnet:?b', '/i', '/c');
INSERT INTO download_episodes (download_id, episode_id) VALUES (2, 31), (2, 32);
`

// upgradeFrom creates a database at version holding data, then opens it,
// which applies the later migrations.
func upgradeFrom(t *testing.T, version int, data string) (*Store, []migration) {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")

	conn, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) <= version || migrations[0].version != 1 {
		t.Fatalf("migrations = %d, want 0001 to beyond %d", len(migrations), version)
	}
	if _, err := conn.ExecContext(ctx, `CREATE TABLE schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	)`); err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations[:version] {
		if err := applyMigration(ctx, conn, m); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.ExecContext(ctx, data); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("open version %d database: %v", version, err)
	}
	t.Cleanup(func() { testutil.Close(t, st) })
	return st, migrations
}

// TestUpgradeFromVersion1 opens a database created by the first release
// (only 0001 applied) and checks that later migrations carry its downloads
// over: every download lists the movie or episodes it holds.
func TestUpgradeFromVersion1(t *testing.T) {
	ctx := context.Background()
	st, migrations := upgradeFrom(t, 1, v1Data)

	var version int
	if err := st.DB.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if want := migrations[len(migrations)-1].version; version != want {
		t.Errorf("schema version = %d, want %d", version, want)
	}

	movies, err := st.ListDownloadItemMovies(ctx, 1)
	if err != nil || len(movies) != 1 || movies[0].ID != 10 {
		t.Errorf("movie download items = %+v, %v", movies, err)
	}
	eps, err := st.ListDownloadItemEpisodes(ctx, 2)
	if err != nil || len(eps) != 2 || eps[0].ID != 31 || eps[1].ID != 32 {
		t.Errorf("episode download items = %+v, %v", eps, err)
	}
	if rest, _ := st.ListDownloadItemMovies(ctx, 2); len(rest) != 0 {
		t.Errorf("TV download lists movies %+v", rest)
	}
	var tables int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'download_episodes'`).Scan(&tables); err != nil || tables != 0 {
		t.Errorf("download_episodes still exists (%d, %v)", tables, err)
	}
}

// TestUpgradeFromVersion2 checks that downloads from before 0003 start with
// no idle time and replace nothing, and that failures outlive a download.
func TestUpgradeFromVersion2(t *testing.T) {
	ctx := context.Background()
	st, _ := upgradeFrom(t, 2, `
INSERT INTO root_folders (id, media_type, path) VALUES (1, 'movie', '/m');
INSERT INTO movies (id, tmdb_id, title, root_folder_id) VALUES (10, 900001, 'The Glass Orchard', 1);
INSERT INTO downloads (id, movie_id, info_hash, release_title, quality, magnet, incomplete_dir, complete_dir)
VALUES (1, 10, 'aaaa', 'The.Glass.Orchard.1999.1080p.BluRay.x264-GRP', 'Bluray-1080p', 'magnet:?a', '/i', '/c');`)

	d, err := st.GetDownload(ctx, 1)
	if err != nil || d.IdleSeconds != 0 || d.ReplaceExisting {
		t.Errorf("old download = %+v, %v", d, err)
	}
	movie := int64(10)
	if err := st.AddFailedRelease(ctx, db.AddFailedReleaseParams{InfoHash: "aaaa", ReleaseTitle: d.ReleaseTitle, MovieID: &movie, Reason: "stalled"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DeleteDownload(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if rows, err := st.ListFailedReleases(ctx); err != nil || len(rows) != 1 {
		t.Errorf("failures after removing the download = %+v, %v", rows, err)
	}
	if err := st.AddFailedRelease(ctx, db.AddFailedReleaseParams{InfoHash: "bbbb", ReleaseTitle: "x", Reason: "for nothing"}); err == nil {
		t.Error("a failure for neither a movie nor an episode was accepted")
	}
}

// TestUpgradeFromVersion3 checks that titles and files from before 0004 are
// kept, count as out, and are picked up to have their new facts filled in.
func TestUpgradeFromVersion3(t *testing.T) {
	ctx := context.Background()
	st, _ := upgradeFrom(t, 3, `
INSERT INTO root_folders (id, media_type, path) VALUES (1, 'movie', '/m'), (2, 'tv', '/t');
INSERT INTO movies (id, tmdb_id, title, root_folder_id) VALUES (10, 900001, 'The Glass Orchard', 1);
INSERT INTO movies (id, tmdb_id, title, root_folder_id, file_path) VALUES (11, 900002, 'Paper Lanterns', 1, '/m/lanterns.mkv');
INSERT INTO series (id, tmdb_id, title, root_folder_id, monitored) VALUES (20, 800001, 'Harbor Watch', 2, 0);
INSERT INTO episodes (id, series_id, season, episode, file_path) VALUES (31, 20, 1, 1, '/t/e1.mkv');`)

	wanted, err := st.ListWantedMovies(ctx, "2026-11-23")
	if err != nil || len(wanted) != 1 || wanted[0].ID != 10 || wanted[0].Rating != nil {
		t.Errorf("wanted = %+v, %v", wanted, err)
	}
	stale, err := st.ListMoviesToRefresh(ctx, db.ListMoviesToRefreshParams{Before: "2026-11-16T00:00:00Z", Today: "2026-11-23"})
	if err != nil || len(stale) != 2 {
		t.Errorf("movies to refresh = %+v, %v", stale, err)
	}
	if series, err := st.ListSeriesToRefresh(ctx); err != nil || len(series) != 1 {
		t.Errorf("series to refresh = %+v, %v; want the unmonitored one without a rating", series, err)
	}
	movies, err := st.ListMoviesMissingFileSize(ctx)
	if err != nil || len(movies) != 1 || movies[0].ID != 11 {
		t.Errorf("movies without a size = %+v, %v", movies, err)
	}
	if eps, err := st.ListEpisodesMissingFileSize(ctx); err != nil || len(eps) != 1 {
		t.Errorf("episodes without a size = %+v, %v", eps, err)
	}
}

// TestUpgradeFromVersion4 checks that downloads from before 0005 do not
// wait for the user, and that one that does stops waiting once imported.
func TestUpgradeFromVersion4(t *testing.T) {
	ctx := context.Background()
	st, _ := upgradeFrom(t, 4, `
INSERT INTO root_folders (id, media_type, path) VALUES (2, 'tv', '/t');
INSERT INTO series (id, tmdb_id, title, root_folder_id) VALUES (20, 800001, 'Harbor Watch', 2);
INSERT INTO downloads (id, series_id, info_hash, release_title, quality, magnet, incomplete_dir, complete_dir, status)
VALUES (1, 20, 'aaaa', 'Harbor Watch', 'WEBDL-1080p', 'magnet:?a', '/i', '/c', 'completed');`)

	if d, err := st.GetDownload(ctx, 1); err != nil || d.NeedsMatch {
		t.Errorf("old download = %+v, %v", d, err)
	}
	why := "2 files"
	if err := st.MarkDownloadNeedsMatch(ctx, db.MarkDownloadNeedsMatchParams{ID: 1, Error: &why}); err != nil {
		t.Fatal(err)
	}
	if d, err := st.GetDownload(ctx, 1); err != nil || !d.NeedsMatch || d.Status != "completed" {
		t.Errorf("waiting download = %+v, %v", d, err)
	}
	if err := st.MarkDownloadImported(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if d, err := st.GetDownload(ctx, 1); err != nil || d.NeedsMatch || d.Error != nil {
		t.Errorf("imported download = %+v, %v", d, err)
	}
}

// TestUpgradeFromVersion5 checks that settings from before 0006 get no
// seeding limits, and that old downloads keep seeding until one is reached.
func TestUpgradeFromVersion5(t *testing.T) {
	ctx := context.Background()
	st, _ := upgradeFrom(t, 5, `
INSERT INTO download_settings (id, incomplete_dir, complete_dir) VALUES (1, '/i', '/c');
INSERT INTO downloads (id, info_hash, release_title, quality, magnet, incomplete_dir, complete_dir, status)
VALUES (1, 'aaaa', 'Harbor Watch', 'WEBDL-1080p', 'magnet:?a', '/i', '/c', 'imported');`)

	set, err := st.GetDownloadSettings(ctx)
	if err != nil || set.SeedRatioLimit != 0 || set.SeedTimeLimitHours != 0 || set.UploadLimitKB != 0 {
		t.Errorf("old settings = %+v, %v", set, err)
	}
	if rows, err := st.ListSeedingDownloads(ctx); err != nil || len(rows) != 1 || rows[0].UploadedBytes != 0 || rows[0].SeededSeconds != 0 {
		t.Errorf("seeding = %+v, %v", rows, err)
	}
	if err := st.StopSeeding(ctx, db.StopSeedingParams{ID: 1, UploadedBytes: 7, SeededSeconds: 60}); err != nil {
		t.Fatal(err)
	}
	if rows, err := st.ListSeedingDownloads(ctx); err != nil || len(rows) != 0 {
		t.Errorf("seeding after the limit = %+v, %v", rows, err)
	}

	// The list must not read the large rows.
	var id, parent, unused int
	var plan string
	if err := st.DB.QueryRowContext(ctx, `EXPLAIN QUERY PLAN SELECT id, info_hash, status, uploaded_bytes, seeded_seconds FROM downloads WHERE seeding_stopped = 0`).Scan(&id, &parent, &unused, &plan); err != nil || !strings.Contains(plan, "COVERING INDEX downloads_seeding") {
		t.Errorf("query plan = %q, %v", plan, err)
	}
}

// TestUpgradeFromVersion6 checks that the admin password from before
// accounts becomes the user "admin", who stays signed in.
func TestUpgradeFromVersion6(t *testing.T) {
	ctx := context.Background()
	st, _ := upgradeFrom(t, 6, `
INSERT INTO app_settings (id, api_key, password_hash) VALUES (1, 'fictional-api-key', 'fictional-hash');
INSERT INTO sessions (id_hash, expires_at) VALUES ('abc', '2999-01-01T00:00:00Z');`)

	user, err := st.GetUserByUsername(ctx, "admin")
	if err != nil || user.ID != 1 || user.Role != "admin" || user.PasswordHash != "fictional-hash" {
		t.Errorf("admin = %+v, %v", user, err)
	}
	session, err := st.GetValidSession(ctx, db.GetValidSessionParams{IDHash: "abc", Now: "2027-01-01T00:00:00Z"})
	if err != nil || session.User.ID != 1 {
		t.Errorf("session = %+v, %v", session, err)
	}
}

package acquire_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"generic-arr-project/internal/library/acquire"
	"generic-arr-project/internal/library/libtest"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/settings"
	"generic-arr-project/internal/store/db"
)

// An imported download seeds until it reaches a limit. Then it leaves the
// engine for good, and its files stay.
func TestSeedingStopsAtLimit(t *testing.T) {
	ctx := context.Background()
	idx := libtest.FakeIndexer(t, libtest.SeedMovie(t))
	tmdb := libtest.FakeTMDB(t)
	base := t.TempDir()
	env := libtest.NewEnv(t, base, tmdb.URL, libtest.BasicSetup(base), nil)
	svc := env.Svc
	env.UseSites(t, idx.URL+"/")
	site, err := svc.Indexers.CreateIndexer(ctx, libtest.SiteIndexer("good", idx.URL+"/"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Indexers.TestIndexer(ctx, site.ID); err != nil {
		t.Fatal(err)
	}
	movie, err := svc.Media.AddMovie(ctx, media.AddMovieInput{TMDBID: 900001})
	if err != nil {
		t.Fatal(err)
	}
	auto, err := svc.Acquire.AutoSearch(ctx, acquire.MovieTarget(movie.TMDBID))
	if err != nil || len(auto.Grabbed) != 1 {
		t.Fatalf("auto search = %+v, %v", auto, err)
	}
	id, hash := auto.Grabbed[0].ID, auto.Grabbed[0].InfoHash
	process := func() {
		t.Helper()
		if err := svc.Acquire.ProcessDownloads(ctx); err != nil {
			t.Fatal(err)
		}
	}
	seeding := func() bool {
		_, ok := svc.Engine.CurrentEngine().Get(hash)
		return ok
	}
	// reported is what the queue says about seeding.
	reported := func() *acquire.Seeding {
		t.Helper()
		queue, err := svc.Acquire.Queue(ctx, acquire.QueueFilter{})
		if err != nil || len(queue) != 1 {
			t.Fatalf("queue = %+v, %v", queue, err)
		}
		return queue[0].Seeding
	}
	if reported() != nil {
		t.Error("queue reports seeding before the import")
	}
	for deadline := time.Now().Add(60 * time.Second); movie.FilePath == nil; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("not imported in time")
		}
		process()
		if movie, err = svc.Media.Movie(ctx, movie.ID); err != nil {
			t.Fatal(err)
		}
	}

	// It has seeded for 3 hours, as counted before a restart.
	svc.Stop()
	if err := env.Store.SaveSeeding(ctx, db.SaveSeedingParams{ID: id, UploadedBytes: 5, SeededSeconds: 3 * 3600}); err != nil {
		t.Fatal(err)
	}
	env = libtest.NewEnv(t, base, tmdb.URL, nil, env.Store)
	svc = env.Svc
	limit := func(hours int64) {
		t.Helper()
		if _, err := svc.Settings.UpdateSeedingSettings(ctx, settings.SeedingSettings{TimeLimitHours: hours}); err != nil {
			t.Fatal(err)
		}
		process()
	}
	process()
	if !seeding() {
		t.Fatal("stopped seeding without a limit")
	}
	if got := reported(); got == nil || got.UploadedBytes != 5 || got.SeededSeconds < 3*3600 {
		t.Errorf("queue reports seeding %+v, want 5 bytes and 3 hours", got)
	}
	limit(4)
	if !seeding() {
		t.Fatal("stopped seeding before the limit")
	}
	limit(3)
	if seeding() {
		t.Fatal("still seeding at the limit")
	}
	if got := reported(); got != nil {
		t.Errorf("queue reports seeding %+v after the limit", got)
	}
	row, err := env.Store.GetDownload(ctx, id)
	if err != nil || !row.SeedingStopped || row.Status != media.DownloadImported || row.SeededSeconds < 3*3600 {
		t.Errorf("download after the limit = status %s, stopped %v, %d s, %v", row.Status, row.SeedingStopped, row.SeededSeconds, err)
	}
	for _, file := range []string{*movie.FilePath, filepath.Join(base, "complete", libtest.ReleaseName, "movie.mkv")} {
		if _, err := os.Stat(file); err != nil {
			t.Errorf("file is gone: %v", err)
		}
	}

	// Neither lifting the limit nor a new engine starts it again.
	limit(0)
	if err := svc.Engine.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	process()
	if seeding() {
		t.Error("seeding again after a restart")
	}
}

package library_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"generic-arr-project/internal/library"
	"generic-arr-project/internal/library/acquire"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/libtest"
	"generic-arr-project/internal/library/media"
)

const (
	stalledName = "The.Glass.Orchard.1999.1080p.BluRay.x264-MOSS"
	noVideoName = "The.Glass.Orchard.1999.1080p.BluRay.x264-FERN"
	goodName    = "The.Glass.Orchard.1999.1080p.BluRay.x264-QUILL"
)

var movieFiles = map[string]int64{"movie.mkv": 60}

// offerEnv is a library with one indexer that lists offers.
func offerEnv(t *testing.T, tmdbURL string, offers ...libtest.Offer) (*libtest.Env, string) {
	t.Helper()
	site := libtest.FakeOffers(t, offers...)
	base := t.TempDir()
	env := libtest.NewEnv(t, base, tmdbURL, libtest.BasicSetup(base), nil)
	env.UseSites(t, site.URL+"/")
	ix, err := env.Svc.Indexers.CreateIndexer(t.Context(), libtest.SiteIndexer("offers", site.URL+"/"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.Svc.Indexers.TestIndexer(t.Context(), ix.ID); err != nil {
		t.Fatal(err)
	}
	return env, base
}

func addOrchard(t *testing.T, svc *library.Services) media.Movie {
	t.Helper()
	movie, err := svc.Media.AddMovie(t.Context(), media.AddMovieInput{TMDBID: 900001})
	if err != nil {
		t.Fatal(err)
	}
	return movie
}

func downloadNamed(t *testing.T, svc *library.Services, title string) (acquire.Download, bool) {
	t.Helper()
	queue, err := svc.Acquire.Queue(context.Background(), acquire.QueueFilter{})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(queue, func(d acquire.Download) bool { return d.ReleaseTitle == title })
	if i < 0 {
		return acquire.Download{}, false
	}
	return queue[i], true
}

func status(t *testing.T, svc *library.Services, title string) string {
	t.Helper()
	d, _ := downloadNamed(t, svc, title)
	return d.Status
}

func releaseNamed(t *testing.T, svc *library.Services, target acquire.Target, title string) acquire.ReleaseResult {
	t.Helper()
	res, err := svc.Acquire.Search(context.Background(), target, "")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(res.Releases, func(r acquire.ReleaseResult) bool { return r.Title == title })
	if i < 0 {
		t.Fatalf("no release %s among %+v", title, res.Releases)
	}
	return res.Releases[i]
}

// passTime runs the scheduler's work once per minute for d of clock time.
func passTime(t *testing.T, env *libtest.Env, now *time.Time, d time.Duration) {
	t.Helper()
	for end := now.Add(d); now.Before(end); {
		*now = now.Add(time.Minute)
		if err := env.Svc.Acquire.ProcessDownloads(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}

// A download without progress for six hours is given up on, and the next
// best release takes its place. The bad one stays remembered.
func TestStalledDownloadIsReplaced(t *testing.T) {
	ctx := context.Background()
	seeder := libtest.NewSeeder(t)
	env, base := offerEnv(t, libtest.FakeTMDB(t).URL,
		libtest.Offer{Title: stalledName, Magnet: seeder.Stalled(t, stalledName), SizeMiB: 60},
		libtest.Offer{Title: goodName, Magnet: seeder.Seed(t, goodName, movieFiles), SizeMiB: 60})
	svc := env.Svc
	now := time.Now()
	env.SetNow(func() time.Time { return now })
	movie := addOrchard(t, svc)

	auto, err := svc.Acquire.AutoSearch(ctx, acquire.MovieTarget(movie.TMDBID))
	if err != nil || len(auto.Grabbed) != 1 || auto.Grabbed[0].ReleaseTitle != stalledName {
		t.Fatalf("auto search = %+v, %v; want the stalled release", auto, err)
	}
	id := auto.Grabbed[0].ID
	eng := svc.Engine.CurrentEngine()
	waitFor(t, svc, "a peer", func() bool { return eng.Online() })

	// Time paused, and time arrd was not looking, do not count.
	passTime(t, env, &now, 3*time.Hour)
	if err := svc.Acquire.PauseDownload(ctx, id); err != nil {
		t.Fatal(err)
	}
	passTime(t, env, &now, 8*time.Hour)
	if err := svc.Acquire.ResumeDownload(ctx, id); err != nil {
		t.Fatal(err)
	}
	now = now.Add(48 * time.Hour)
	waitFor(t, svc, "a peer after resuming", func() bool { return eng.Online() })
	passTime(t, env, &now, 2*time.Hour)
	if got := status(t, svc, stalledName); got != media.DownloadDownloading {
		t.Fatalf("after five hours that count, status = %s", got)
	}

	// The time so far survives a restart.
	svc.Stop()
	env = libtest.NewEnv(t, base, libtest.FakeTMDB(t).URL, nil, env.Store)
	svc = env.Svc
	env.SetNow(func() time.Time { return now })
	env.UseSites(t, siteOf(t, svc))
	eng = svc.Engine.CurrentEngine()
	waitFor(t, svc, "a peer after the restart", func() bool { return eng.Online() })
	passTime(t, env, &now, 90*time.Minute)

	d, _ := downloadNamed(t, svc, stalledName)
	if d.Status != media.DownloadFailed || d.Error == nil || *d.Error != "no progress for 6 hours" {
		t.Fatalf("stalled download = %+v (error %v)", d, deref(d.Error))
	}
	waitFor(t, svc, "the next best release", func() bool { return status(t, svc, goodName) == media.DownloadImported })

	if err := svc.Acquire.RemoveDownload(ctx, d.ID, true); err != nil {
		t.Fatal(err)
	}
	r := releaseNamed(t, svc, acquire.MovieTarget(movie.TMDBID), stalledName)
	if r.Accepted || !slices.Contains(r.Rejections, "failed before: no progress for 6 hours") {
		t.Errorf("removed failed release = accepted %v, rejections %v", r.Accepted, r.Rejections)
	}
}

func siteOf(t *testing.T, svc *library.Services) string {
	t.Helper()
	all, err := svc.Indexers.Indexers(context.Background())
	if err != nil || len(all) != 1 {
		t.Fatalf("indexers = %+v, %v", all, err)
	}
	return all[0].Settings["base_url"]
}

// A download without a video fails at once. After three failures arrd
// leaves the movie alone until the user searches or picks a release.
func TestThreeFailuresLeaveItToTheUser(t *testing.T) {
	ctx := context.Background()
	seeder := libtest.NewSeeder(t)
	var offers []libtest.Offer
	for _, group := range []string{"MOSS", "FERN", "PIKA"} {
		name := "The.Glass.Orchard.1999.1080p.BluRay.x264-" + group
		offers = append(offers, libtest.Offer{Title: name, Magnet: seeder.Seed(t, name, map[string]int64{"setup.exe": 2}), SizeMiB: 60})
	}
	offers = append(offers, libtest.Offer{Title: goodName, Magnet: seeder.Seed(t, goodName, movieFiles), SizeMiB: 60})
	env, _ := offerEnv(t, libtest.FakeTMDB(t).URL, offers...)
	svc := env.Svc
	movie := addOrchard(t, svc)

	if err := svc.Acquire.SearchWantedMovies(ctx); err != nil {
		t.Fatal(err)
	}
	last := offers[2].Title
	waitFor(t, svc, "the third failure", func() bool { return status(t, svc, last) == media.DownloadFailed })
	d, _ := downloadNamed(t, svc, last)
	if !strings.Contains(deref(d.Error), "no usable video") || !strings.Contains(deref(d.Error), "3 releases have failed") {
		t.Errorf("third failure says %q", deref(d.Error))
	}

	// Neither of the automatic searches picks the good release.
	if err := svc.Acquire.SearchWantedMovies(ctx); err != nil {
		t.Fatal(err)
	}
	if rss, err := svc.Acquire.RSSSync(ctx); err != nil || rss.Releases == 0 || len(rss.Grabbed) != 0 {
		t.Errorf("rss = %+v, %v; want releases seen and none grabbed", rss, err)
	}
	if _, ok := downloadNamed(t, svc, goodName); ok {
		t.Fatal("a fourth release was grabbed automatically")
	}

	auto, err := svc.Acquire.AutoSearch(ctx, acquire.MovieTarget(movie.TMDBID))
	if err != nil || len(auto.Grabbed) != 1 || auto.Grabbed[0].ReleaseTitle != goodName {
		t.Fatalf("search by the user = %+v, %v; want %s", auto, err, goodName)
	}
	waitFor(t, svc, "import", func() bool { return status(t, svc, goodName) == media.DownloadImported })
}

// "Grab anyway" downloads a release that failed before, in place of the
// failed download.
func TestGrabAnywayAfterFailure(t *testing.T) {
	ctx := context.Background()
	seeder := libtest.NewSeeder(t)
	env, _ := offerEnv(t, libtest.FakeTMDB(t).URL,
		libtest.Offer{Title: noVideoName, Magnet: seeder.Seed(t, noVideoName, map[string]int64{"setup.exe": 2}), SizeMiB: 60})
	svc := env.Svc
	movie := addOrchard(t, svc)
	target := acquire.MovieTarget(movie.TMDBID)
	if _, err := svc.Acquire.AutoSearch(ctx, target); err != nil {
		t.Fatal(err)
	}
	waitFor(t, svc, "the failure", func() bool { return status(t, svc, noVideoName) == media.DownloadFailed })
	failed, _ := downloadNamed(t, svc, noVideoName)

	if again, err := svc.Acquire.AutoSearch(ctx, target); err != nil || len(again.Grabbed) != 0 {
		t.Errorf("auto search grabbed the failed release again: %+v, %v", again, err)
	}
	dl, err := svc.Acquire.Grab(ctx, target, releaseNamed(t, svc, target, noVideoName))
	if err != nil {
		t.Fatalf("grab anyway: %v", err)
	}
	queue, _ := svc.Acquire.Queue(ctx, acquire.QueueFilter{})
	if len(queue) != 1 || queue[0].ID != dl.ID || dl.ID == failed.ID && dl.Status == media.DownloadFailed || queue[0].Status != media.DownloadDownloading {
		t.Errorf("queue = %+v, want only the new download", queue)
	}
	var conflict *apperr.ConflictError
	if _, err := svc.Acquire.Grab(ctx, target, releaseNamed(t, svc, target, noVideoName)); !errors.As(err, &conflict) {
		t.Errorf("grabbing an active download again: %v, want a conflict", err)
	}
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

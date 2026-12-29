package library_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"generic-arr-project/internal/library/acquire"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/libtest"
	"generic-arr-project/internal/library/media"
)

// The user's own magnet link goes to the movie they chose, whatever it is
// called and whatever the quality limits say.
func TestOwnMagnetWithOddName(t *testing.T) {
	ctx := context.Background()
	const name = "upload_0042"
	magnet := libtest.NewSeeder(t).Seed(t, name, map[string]int64{"g.o.HDCAM.480p.mkv": 60})
	start := strings.Index(magnet, "&dn=")
	nameless := magnet[:start] + magnet[strings.Index(magnet, "&x.pe="):]

	base := t.TempDir()
	env := libtest.NewEnv(t, base, libtest.FakeTMDB(t).URL, libtest.BasicSetup(base), nil)
	svc := env.Svc
	// The movie is not in the library yet: adding the release adds it.
	dl, err := svc.Acquire.GrabOwn(ctx, acquire.MovieTarget(900001), acquire.OwnRelease{Magnet: "  " + nameless + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	if dl.ReleaseTitle != "Name not known yet" || dl.IndexerID != nil || dl.MovieID == nil {
		t.Errorf("own download = %+v", dl)
	}
	waitFor(t, svc, "import", func() bool { return status(t, svc, name) == media.DownloadImported })
	movie, err := svc.Media.Movie(ctx, *dl.MovieID)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, "Movies", "The Glass Orchard (1999)", "The Glass Orchard (1999) [CAM-480p].mkv")
	if deref(movie.FilePath) != want {
		t.Errorf("file = %s, want %s", deref(movie.FilePath), want)
	}
	if d, _ := downloadNamed(t, svc, name); d.Size != 60<<20 {
		t.Errorf("size = %d, want the torrent's", d.Size)
	}
}

// A .torrent file goes to the episode the user chose although its name
// says another one.
func TestOwnTorrentFileForEpisode(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	env := libtest.NewEnv(t, base, libtest.FakeTVTMDB(t).URL, libtest.BasicSetup(base), nil)
	svc := env.Svc
	env.SetNow(func() time.Time { return time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC) })
	// The data is there already, so no peer is needed.
	file := libtest.WriteRelease(t, filepath.Join(base, "incomplete"), "hw-misc", map[string]int64{"Harbor.Watch.S09E09.mkv": 25})

	dl, err := svc.Acquire.GrabOwn(ctx, acquire.EpisodeTarget(800001, 1, 2), acquire.OwnRelease{Torrent: file})
	if err != nil {
		t.Fatal(err)
	}
	if dl.ReleaseTitle != "hw-misc" || dl.Size != 25<<20 {
		t.Errorf("own download = %+v", dl)
	}
	waitFor(t, svc, "import", func() bool { return status(t, svc, "hw-misc") == media.DownloadImported })
	eps, err := svc.Media.SeriesEpisodes(ctx, *dl.SeriesID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range eps {
		if want := e.Season == 1 && e.Episode == 2; (e.FilePath != nil) != want {
			t.Errorf("S%02dE%02d has a file: %v, want %v", e.Season, e.Episode, e.FilePath != nil, want)
		}
	}
}

func TestOwnReleaseErrors(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	env := libtest.NewEnv(t, base, libtest.FakeTMDB(t).URL, libtest.BasicSetup(base), nil)
	svc := env.Svc
	const magnet = "magnet:?xt=urn:btih:00000000000000000000000000000000000000aa"
	for name, c := range map[string]struct {
		own   acquire.OwnRelease
		field string
	}{
		"nothing":        {acquire.OwnRelease{Magnet: " "}, "magnet"},
		"both":           {acquire.OwnRelease{Magnet: magnet, Torrent: []byte("x")}, "magnet"},
		"web link":       {acquire.OwnRelease{Magnet: "https://example.invalid/movie"}, "magnet"},
		"cut-off magnet": {acquire.OwnRelease{Magnet: "magnet:?xt=urn:btih:00aa"}, "magnet"},
		"no hash":        {acquire.OwnRelease{Magnet: "magnet:?dn=Something"}, "magnet"},
		"not a torrent":  {acquire.OwnRelease{Torrent: []byte("<html>")}, "torrent"},
		"empty info":     {acquire.OwnRelease{Torrent: []byte("d4:infodee")}, "torrent"},
	} {
		var invalid *apperr.ValidationError
		if _, err := svc.Acquire.GrabOwn(ctx, acquire.MovieTarget(900001), c.own); !errors.As(err, &invalid) || invalid.Field != c.field {
			t.Errorf("%s: err = %v, want a %s validation error", name, err, c.field)
		}
	}

	// With the VPN down nothing is downloaded, or added to the library.
	env.Factory.VPNErr = errors.New("handshake timed out")
	if _, err := svc.VPN.SetVPN(ctx, libtest.WGInput(libtest.TestWG)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Acquire.GrabOwn(ctx, acquire.MovieTarget(900001), acquire.OwnRelease{Magnet: magnet}); err == nil {
		t.Error("own release accepted while the VPN is down")
	}
	if movies, _ := svc.Media.Movies(ctx); len(movies) != 0 {
		t.Errorf("library = %+v, want nothing added", movies)
	}
}

// When the user's own release fails, arrd says so and picks nothing else,
// now or in a later automatic search.
func TestFailedOwnReleaseIsNotReplaced(t *testing.T) {
	ctx := context.Background()
	seeder := libtest.NewSeeder(t)
	env, _ := offerEnv(t, libtest.FakeTMDB(t).URL,
		libtest.Offer{Title: goodName, Magnet: seeder.Seed(t, goodName, movieFiles), SizeMiB: 60})
	svc := env.Svc
	movie := addOrchard(t, svc) // monitored
	own := seeder.Seed(t, "my-upload", map[string]int64{"readme.txt": 1})
	if _, err := svc.Acquire.GrabOwn(ctx, acquire.MovieTarget(movie.TMDBID), acquire.OwnRelease{Magnet: own}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, svc, "the failure", func() bool { return status(t, svc, "my-upload") == media.DownloadFailed })
	if d, _ := downloadNamed(t, svc, "my-upload"); !strings.Contains(deref(d.Error), "arrd won't pick a different one") {
		t.Errorf("error = %q", deref(d.Error))
	}
	if err := svc.Acquire.SearchWantedMovies(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Acquire.RSSSync(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := downloadNamed(t, svc, goodName); ok {
		t.Error("arrd picked a different release")
	}
}

// A release the user picks replaces the file they have: the old one is
// deleted once the new one is in place. Automatic searches never do.
func TestChosenReleaseReplacesFile(t *testing.T) {
	ctx := context.Background()
	const hdName, otherHD = "The.Glass.Orchard.1999.720p.BluRay.x264-PIKA", "The.Glass.Orchard.1999.720p.BluRay.x264-LuMEN"
	seeder := libtest.NewSeeder(t)
	env, base := offerEnv(t, libtest.FakeTMDB(t).URL,
		libtest.Offer{Title: goodName, Magnet: seeder.Seed(t, goodName, movieFiles), SizeMiB: 60},
		libtest.Offer{Title: hdName, Magnet: seeder.Seed(t, hdName, map[string]int64{"movie.mkv": 55}), SizeMiB: 55},
		libtest.Offer{Title: otherHD, Magnet: seeder.Seed(t, otherHD, map[string]int64{"movie.mkv": 52}), SizeMiB: 52})
	svc := env.Svc
	movie := addOrchard(t, svc)
	target := acquire.MovieTarget(movie.TMDBID)
	if _, err := svc.Acquire.AutoSearch(ctx, target); err != nil {
		t.Fatal(err)
	}
	waitFor(t, svc, "the first import", func() bool { return status(t, svc, goodName) == media.DownloadImported })
	folder := filepath.Join(base, "Movies", "The Glass Orchard (1999)")
	first := filepath.Join(folder, "The Glass Orchard (1999) [Bluray-1080p].mkv")
	second := filepath.Join(folder, "The Glass Orchard (1999) [Bluray-720p].mkv")
	wantOnly := func(path string, mib int64) {
		t.Helper()
		entries, err := os.ReadDir(folder)
		if err != nil || len(entries) != 1 {
			t.Fatalf("movie folder = %v, %v; want one file", entries, err)
		}
		if info, err := os.Stat(path); err != nil || info.Size() != mib<<20 {
			t.Fatalf("%s: %v, %v; want %d MiB", path, info, err, mib)
		}
		if m, _ := svc.Media.Movie(ctx, movie.ID); deref(m.FilePath) != path {
			t.Fatalf("recorded file = %s, want %s", deref(m.FilePath), path)
		}
	}
	wantOnly(first, 60)

	var conflict *apperr.ConflictError
	if _, err := svc.Acquire.AutoSearch(ctx, target); !errors.As(err, &conflict) {
		t.Errorf("automatic search for a movie with a file: %v, want a conflict", err)
	}

	// Another quality: a new name, and the old file goes.
	if _, err := svc.Acquire.Grab(ctx, target, releaseNamed(t, svc, target, hdName)); err != nil {
		t.Fatal(err)
	}
	wantOnly(first, 60) // kept while the new one downloads
	waitFor(t, svc, "the replacement", func() bool { return status(t, svc, hdName) == media.DownloadImported })
	wantOnly(second, 55)

	// The same quality: the new file takes the old one's name.
	if _, err := svc.Acquire.Grab(ctx, target, releaseNamed(t, svc, target, otherHD)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, svc, "the second replacement", func() bool { return status(t, svc, otherHD) == media.DownloadImported })
	wantOnly(second, 52)

	// Back to the first release: it is still seeding, so its files are used
	// where they are.
	goBack := func(name string) {
		t.Helper()
		earlier, _ := downloadNamed(t, svc, name)
		dl, err := svc.Acquire.Grab(ctx, target, releaseNamed(t, svc, target, name))
		if err != nil {
			t.Fatalf("back to %s: %v", name, err)
		}
		waitFor(t, svc, "going back to "+name, func() bool { return status(t, svc, name) == media.DownloadImported })
		if queue, _ := svc.Acquire.Queue(ctx, acquire.QueueFilter{}); len(queue) != 3 || dl.ID == earlier.ID {
			t.Fatalf("queue = %+v, want the new download in place of %d", queue, earlier.ID)
		}
	}
	data := filepath.Join(base, "complete", goodName, "movie.mkv")
	before, err := os.Stat(data)
	if err != nil {
		t.Fatal(err)
	}
	goBack(goodName)
	wantOnly(first, 60)
	if after, err := os.Stat(data); err != nil || !os.SameFile(before, after) {
		t.Errorf("the files were downloaded again (%v)", err)
	}

	// With its files gone, wholly or in part, it is downloaded again.
	if err := os.RemoveAll(filepath.Join(base, "complete", hdName)); err != nil {
		t.Fatal(err)
	}
	goBack(hdName)
	wantOnly(second, 55)
	if err := os.Remove(data); err != nil {
		t.Fatal(err)
	}
	goBack(goodName)
	wantOnly(first, 60)
}

// A file that holds several episodes stays until all of them have been
// replaced, and a file arrd has no record of is never overwritten.
func TestReplaceKeepsFilesStillNeeded(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	env := libtest.NewEnv(t, base, libtest.FakeTVTMDB(t).URL, libtest.BasicSetup(base), nil)
	svc := env.Svc
	env.SetNow(func() time.Time { return time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC) })
	incomplete := filepath.Join(base, "incomplete")
	double := libtest.WriteRelease(t, incomplete, "both", map[string]int64{"Harbor.Watch.S01E01E02.1080p.WEB-DL.mkv": 30})
	grab := func(name string, target acquire.Target, file []byte) {
		t.Helper()
		if _, err := svc.Acquire.GrabOwn(ctx, target, acquire.OwnRelease{Torrent: file}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, svc, name, func() bool {
			d, _ := downloadNamed(t, svc, name)
			return d.Status == media.DownloadImported || d.Error != nil
		})
	}
	grab("both", acquire.SeasonTarget(800001, 1), double)
	season := filepath.Join(base, "TV", "Harbor Watch (2019)", "Season 01")
	entries, err := os.ReadDir(season)
	if err != nil || len(entries) != 1 {
		t.Fatalf("season folder = %v, %v", entries, err)
	}
	old := filepath.Join(season, entries[0].Name())

	for i, code := range []string{"one", "two"} {
		file := libtest.WriteRelease(t, incomplete, code, map[string]int64{"720p.WEB-DL.mkv": 25})
		grab(code, acquire.EpisodeTarget(800001, 1, i+1), file)
		_, err := os.Stat(old)
		if kept := err == nil; kept != (i == 0) {
			t.Errorf("after replacing episode %d the shared file is there: %v", i+1, kept)
		}
	}

	// Someone else's file is in the way of episode 3.
	inTheWay := filepath.Join(season, "Harbor Watch (2019) - S01E03 - Fog Bank [WEBDL-720p].mkv")
	if err := os.WriteFile(inTheWay, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	grab("three", acquire.EpisodeTarget(800001, 1, 3), libtest.WriteRelease(t, incomplete, "three", map[string]int64{"720p.WEB-DL.mkv": 26}))
	if d, _ := downloadNamed(t, svc, "three"); !strings.Contains(deref(d.Error), "already exists") {
		t.Errorf("import over an unknown file: status %s, error %q", d.Status, deref(d.Error))
	}
	if b, _ := os.ReadFile(inTheWay); string(b) != "mine" {
		t.Error("an unknown file was overwritten")
	}
}

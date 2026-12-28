package library_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"generic-arr-project/internal/library/acquire"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/libtest"
	"generic-arr-project/internal/library/media"
)

// A finished download whose files arrd can't all tell apart waits for the
// user, keeps seeding, and is imported as they say.
func TestMatchFilesByHand(t *testing.T) {
	const name = "[PIKA] Harbor Watch [1080p WEB-DL x264]"
	ctx := context.Background()
	env, _ := offerEnv(t, libtest.FakeTVTMDB(t).URL,
		libtest.Offer{Title: name, Magnet: libtest.NewSeeder(t).Seed(t, "hw-batch", map[string]int64{
			"[PIKA] Harbor Watch 01 - Pilot.mkv":    21,
			"[PIKA] Harbor Watch 02 - Low Tide.mkv": 22,
			"[PIKA] Harbor Watch - Murky.mkv":       23,
			"[PIKA] Harbor Watch NCOP.mkv":          24,
		}), SizeMiB: 90})
	svc := env.Svc
	env.SetNow(func() time.Time { return time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC) })
	target := acquire.SeasonTarget(800001, 1)
	dl, err := svc.Acquire.Grab(ctx, target, releaseNamed(t, svc, target, name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Acquire.FilesToMatch(ctx, dl.ID); !isConflict(err) {
		t.Errorf("files of a running download: %v, want a conflict", err)
	}
	waitFor(t, svc, "a question", func() bool { return status(t, svc, name) == media.DownloadUnmatched })
	d, _ := downloadNamed(t, svc, name)
	if want := "1 of 4 files needs you to say which episode it is."; d.Error == nil || *d.Error != want {
		t.Errorf("error = %v, want %q", deref(d.Error), want)
	}
	if d.Progress == nil {
		t.Error("the download left the engine, so it no longer seeds")
	}
	// Nothing is imported, or asked again, until the user answers.
	if err := svc.Acquire.ProcessDownloads(ctx); err != nil {
		t.Fatal(err)
	}
	if s := status(t, svc, name); s != media.DownloadUnmatched {
		t.Errorf("status = %s after another pass", s)
	}

	codes := map[int64]string{}
	ids := map[string]int64{}
	eps, err := svc.Media.SeriesEpisodes(ctx, *dl.SeriesID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range eps {
		code := fmt.Sprintf("S%02dE%02d", e.Season, e.Episode)
		codes[e.ID], ids[code] = code, e.ID
		if e.FilePath != nil {
			t.Errorf("%s was imported without asking", code)
		}
	}
	files, err := svc.Acquire.FilesToMatch(ctx, dl.ID)
	if err != nil || len(files.Files) != 4 || !files.ReplacesFiles {
		t.Fatalf("files = %+v, %v", files, err)
	}
	var picks []acquire.FilePick
	leftOut := 0
	for _, f := range files.Files {
		switch {
		case len(f.EpisodeIDs) > 0:
			picks = append(picks, acquire.FilePick{Path: f.Path, EpisodeIDs: f.EpisodeIDs})
		case f.LeftOut:
			leftOut++
		default:
			picks = append(picks, acquire.FilePick{Path: f.Path, EpisodeIDs: []int64{ids["S01E03"]}})
		}
	}
	if leftOut != 1 || len(picks) != 3 {
		t.Fatalf("%d left out and %d picks, want 1 and 3: %+v", leftOut, len(picks), files.Files)
	}

	shared := []acquire.FilePick{picks[0], {Path: picks[1].Path, EpisodeIDs: picks[0].EpisodeIDs}}
	if err := svc.Acquire.ImportMatched(ctx, dl.ID, shared); err == nil || status(t, svc, name) != media.DownloadUnmatched {
		t.Errorf("two files for one episode: %v", err)
	}
	if err := svc.Acquire.ImportMatched(ctx, dl.ID, picks); err != nil {
		t.Fatal(err)
	}
	if d, _ := downloadNamed(t, svc, name); d.Status != media.DownloadImported || d.Error != nil {
		t.Errorf("after importing: %s, %v", d.Status, deref(d.Error))
	}
	got := map[string]int64{}
	eps, _ = svc.Media.SeriesEpisodes(ctx, *dl.SeriesID)
	for _, e := range eps {
		if e.FilePath == nil {
			continue
		}
		info, err := os.Stat(*e.FilePath)
		if err != nil {
			t.Fatal(err)
		}
		got[codes[e.ID]] = info.Size() >> 20
	}
	if want := (map[string]int64{"S01E01": 21, "S01E02": 22, "S01E03": 23}); !maps.Equal(got, want) {
		t.Errorf("imported sizes = %v, want %v (%v)", got, want, slices.Collect(maps.Values(codes)))
	}
	if err := svc.Acquire.ImportMatched(ctx, dl.ID, picks); !isConflict(err) {
		t.Errorf("importing twice: %v, want a conflict", err)
	}
}

// A batch numbered through the whole series is imported without asking.
func TestNumbersAcrossSeasons(t *testing.T) {
	const name = "[PIKA] Harbor Watch [1080p WEB-DL x264]"
	ctx := context.Background()
	env, _ := offerEnv(t, libtest.FakeTVTMDB(t).URL,
		libtest.Offer{Title: name, Magnet: libtest.NewSeeder(t).Seed(t, "hw-batch", map[string]int64{
			"[PIKA] Harbor Watch - 01.mkv": 21, "[PIKA] Harbor Watch - 02.mkv": 22,
			"[PIKA] Harbor Watch - 03.mkv": 23, "[PIKA] Harbor Watch - 04.mkv": 24, "[PIKA] Harbor Watch - 05.mkv": 25,
		}), SizeMiB: 115})
	svc := env.Svc
	target := acquire.SeriesTarget(800001)
	dl, err := svc.Acquire.Grab(ctx, target, releaseNamed(t, svc, target, name))
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, svc, "import", func() bool { return status(t, svc, name) == media.DownloadImported })
	eps, err := svc.Media.SeriesEpisodes(ctx, *dl.SeriesID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"S01E01": 21, "S01E02": 22, "S01E03": 23, "S02E01": 24, "S02E02": 25}
	for _, e := range eps {
		code := fmt.Sprintf("S%02dE%02d", e.Season, e.Episode)
		size := int64(0)
		if e.FileSize != nil {
			size = *e.FileSize >> 20
		}
		if size != want[code] {
			t.Errorf("%s = %d MiB, want %d", code, size, want[code])
		}
	}
}

func isConflict(err error) bool {
	var c *apperr.ConflictError
	return errors.As(err, &c)
}

package library_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"generic-arr-project/internal/library/acquire"
	"generic-arr-project/internal/library/libtest"
	"generic-arr-project/internal/library/media"
)

// A release whose name has no season or episode is never accepted for
// automatic grabs, but one the user picks goes to what they searched for.
func TestChosenReleaseWithoutSeason(t *testing.T) {
	const name = "[PIKA] Harbor Watch [1080p WEB-DL x264 Dual-Audio]"
	for label, c := range map[string]struct {
		target   acquire.Target
		files    map[string]int64
		expected []string
		imported []string
	}{
		"season": {
			acquire.SeasonTarget(800001, 1),
			map[string]int64{"Harbor.Watch.S01E01.mkv": 21, "Harbor.Watch.S01E02.mkv": 22, "Harbor.Watch.S01E03.mkv": 23},
			[]string{"S01E01", "S01E02", "S01E03"}, []string{"S01E01", "S01E02", "S01E03"},
		},
		"series": {
			acquire.SeriesTarget(800001),
			map[string]int64{"Harbor.Watch.S01E01.mkv": 21, "Harbor.Watch.S02E01.mkv": 22},
			[]string{"S01E01", "S01E02", "S01E03", "S02E01", "S02E02"}, []string{"S01E01", "S02E01"},
		},
		"episode": {
			acquire.EpisodeTarget(800001, 1, 2),
			map[string]int64{"video.mkv": 25},
			[]string{"S01E02"}, []string{"S01E02"},
		},
		"season with bare episode numbers": {
			acquire.SeasonTarget(800001, 1),
			map[string]int64{"[PIKA] Harbor Watch 01 - Pilot [1080p] [AAAA0001].mkv": 21, "[PIKA] Harbor Watch 02 - Low Tide [1080p] [AAAA0002].mkv": 22, "[PIKA] Harbor Watch 03 - Fog Bank [1080p] [AAAA0003].mkv": 23},
			[]string{"S01E01", "S01E02", "S01E03"}, []string{"S01E01", "S01E02", "S01E03"},
		},
		// The largest video of several is no guide to which episode it is.
		"episode out of a batch": {
			acquire.EpisodeTarget(800001, 1, 2),
			map[string]int64{"Harbor.Watch.S01E02.mkv": 21, "extra.mkv": 30},
			[]string{"S01E02"}, []string{"S01E02"},
		},
	} {
		t.Run(label, func(t *testing.T) {
			ctx := context.Background()
			env, _ := offerEnv(t, libtest.FakeTVTMDB(t).URL,
				libtest.Offer{Title: name, Magnet: libtest.NewSeeder(t).Seed(t, "hw-batch", c.files), SizeMiB: 66})
			svc := env.Svc
			env.SetNow(func() time.Time { return time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC) })

			r := releaseNamed(t, svc, c.target, name)
			if r.Accepted || !strings.Contains(strings.Join(r.Rejections, ";"), "no season or episode in the name") {
				t.Errorf("release = %+v, want rejected for its name", r)
			}
			dl, err := svc.Acquire.Grab(ctx, c.target, r)
			if err != nil {
				t.Fatal(err)
			}
			if d, _ := downloadNamed(t, svc, name); !slices.Equal(d.Episodes, c.expected) {
				t.Errorf("expected episodes = %v, want %v", d.Episodes, c.expected)
			}
			waitFor(t, svc, "import", func() bool { return status(t, svc, name) == media.DownloadImported })
			eps, err := svc.Media.SeriesEpisodes(ctx, *dl.SeriesID)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range eps {
				code := fmt.Sprintf("S%02dE%02d", e.Season, e.Episode)
				if want := slices.Contains(c.imported, code); (e.FilePath != nil) != want {
					t.Errorf("%s has a file: %v, want %v", code, e.FilePath != nil, want)
				}
			}
		})
	}
}

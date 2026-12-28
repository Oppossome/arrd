package acquire

import (
	"testing"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/store/db"
)

func TestFailureHistory(t *testing.T) {
	ix, movie, episode := int64(1), int64(7), int64(7)
	fail := func(hash string, own bool) db.FailedRelease {
		r := db.FailedRelease{InfoHash: hash, ReleaseTitle: "Release " + hash, MovieID: &movie, Own: own, Reason: "why " + hash}
		if !own {
			r.IndexerID = &ix
		}
		return r
	}
	h := newFailureHistory([]db.FailedRelease{fail("aa", false), fail("bb", false)})
	it := downloadItem{movie: true, id: movie}
	if h.leftToUser(it) {
		t.Error("two failures already leave it to the user")
	}
	if h.leftToUser(downloadItem{id: episode}) {
		t.Error("an episode shares a movie's failures")
	}
	for _, c := range []struct {
		hash, title string
		indexer     int64
		want        string
	}{
		{"AA", "Renamed", 2, "why aa"},  // the same torrent anywhere
		{"", "Release aa", 1, "why aa"}, // no hash: by name, on its indexer
		{"", "Release aa", 2, ""},       // another indexer's may differ
		{"cc", "Release aa", 1, ""},     // a different torrent with that name
	} {
		if why, failed := h.reason(c.hash, c.title, c.indexer); why != c.want || failed != (c.want != "") {
			t.Errorf("reason(%q, %q, %d) = %q, %v; want %q", c.hash, c.title, c.indexer, why, failed, c.want)
		}
	}
	if h := newFailureHistory([]db.FailedRelease{fail("aa", false), fail("bb", false), fail("cc", false)}); !h.leftToUser(it) {
		t.Error("three failures do not leave it to the user")
	}
	if h := newFailureHistory([]db.FailedRelease{fail("aa", true)}); !h.leftToUser(it) {
		t.Error("the user's own failed release does not leave it to them")
	}
	if h := newFailureHistory([]db.FailedRelease{fail("aa", true), fail("bb", false)}); h.leftToUser(it) {
		t.Error("a release picked after the user's own failed is not followed by the next best")
	}
}

func TestChosenEpisodeFile(t *testing.T) {
	chosen := db.Episode{Season: 1, Episode: 2}
	for name, c := range map[string]struct {
		files []importer.File
		want  string
	}{
		"only file, other number":   {[]importer.File{{Path: "Show.S09E09.mkv", Size: 1}}, "Show.S09E09.mkv"},
		"named beats larger":        {[]importer.File{{Path: "big.mkv", Size: 9}, {Path: "Show.S01E02.mkv", Size: 1}}, "Show.S01E02.mkv"},
		"largest without a number":  {[]importer.File{{Path: "a.mkv", Size: 1}, {Path: "b.mkv", Size: 2}, {Path: "Show.S01E03.mkv", Size: 9}}, "b.mkv"},
		"only other episodes exist": {[]importer.File{{Path: "Show.S01E03.mkv", Size: 1}, {Path: "Show.S01E04.mkv", Size: 2}}, ""},
	} {
		f, ok := chosenEpisodeFile(c.files, episodeNames{all: []db.Episode{chosen}}, chosen)
		if f.Path != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q, %v; want %q", name, f.Path, ok, c.want)
		}
	}
}

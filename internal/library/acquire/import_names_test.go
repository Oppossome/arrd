package acquire

import (
	"fmt"
	"slices"
	"testing"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/release"
	"generic-arr-project/internal/store/db"
)

func seasonEpisodes(season, count int) []db.Episode {
	eps := make([]db.Episode, count)
	for i := range eps {
		eps[i] = db.Episode{Season: int64(season), Episode: int64(i + 1)}
	}
	return eps
}

func numberedFiles(folder string, first, last int) []importer.File {
	var files []importer.File
	for n := first; n <= last; n++ {
		files = append(files, importer.File{Path: fmt.Sprintf("%s/[PIKA] Harbor Watch - %02d [480p].mkv", folder, n), Size: int64(n)})
	}
	return files
}

// A number without a season is only used when its season is clear.
func TestEpisodeNamesWithoutSeason(t *testing.T) {
	const batch = "[PIKA] Harbor Watch [480p]"
	one, two := seasonEpisodes(1, 13), seasonEpisodes(2, 13)
	all := slices.Concat(one, two)
	for name, c := range map[string]struct {
		files    []importer.File
		expected []db.Episode
		want     string // the first file's episode
	}{
		"first season":                 {numberedFiles(batch, 1, 13), one, "S01E01"},
		"later season":                 {numberedFiles(batch, 1, 13), two, "S02E01"},
		"later season, whole series":   {numberedFiles(batch, 1, 26), two, ""},
		"first season, whole series":   {numberedFiles(batch, 1, 26), one, "S01E01"},
		"several seasons":              {numberedFiles(batch, 1, 26), all, ""},
		"several seasons, own folders": {numberedFiles(batch+"/Season 2", 4, 6), all, "S02E04"},
	} {
		names := newEpisodeNames(release.Parse(batch), db.Series{Title: "Harbor Watch"}, c.files, c.expected, all)
		got := ""
		if info := names.read(c.files[0].Path); info.IsTV {
			got = fmt.Sprintf("S%02dE%02d", info.Season, info.Episodes[0])
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The user's own batch for one episode gives that episode, not the
// largest file.
func TestChosenEpisodeInNumberedBatch(t *testing.T) {
	one := seasonEpisodes(1, 13)
	files := numberedFiles("batch", 1, 13)
	names := newEpisodeNames(release.Info{}, db.Series{Title: "Harbor Watch"}, files, one[1:2], one)
	if f, ok := chosenEpisodeFile(files, names, one[1]); !ok || f.Path != files[1].Path {
		t.Errorf("chose %q, want %q", f.Path, files[1].Path)
	}
}

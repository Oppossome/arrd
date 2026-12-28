package acquire

import (
	"fmt"
	"slices"
	"testing"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/store/db"
)

func seasonEpisodes(season, count int) []db.Episode {
	eps := make([]db.Episode, count)
	for i := range eps {
		eps[i] = db.Episode{ID: int64(season*100 + i + 1), Season: int64(season), Episode: int64(i + 1)}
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

func harborWatch(release string, files []importer.File, expected, all []db.Episode) seriesImport {
	return seriesImport{
		download: db.Download{ReleaseTitle: release}, series: db.Series{Title: "Harbor Watch"},
		videos: files, expected: expected, all: all,
	}
}

func matchedCode(m fileMatch) string {
	if len(m.episodes) == 0 {
		return ""
	}
	return episodeCode(m.episodes[0])
}

// A number without a season is only used when it is clear what it counts.
func TestEpisodeNamesWithoutSeason(t *testing.T) {
	const batch = "[PIKA] Harbor Watch [480p]"
	one, two := seasonEpisodes(1, 13), seasonEpisodes(2, 13)
	all := slices.Concat(seasonEpisodes(0, 2), one, two)
	for name, c := range map[string]struct {
		files       []importer.File
		expected    []db.Episode
		first, last string // the episodes of the first and last file
	}{
		"first season":                 {numberedFiles(batch, 1, 13), one, "S01E01", "S01E13"},
		"later season":                 {numberedFiles(batch, 1, 13), two, "S02E01", "S02E13"},
		"later season, whole series":   {numberedFiles(batch, 1, 26), two, "S01E01", "S02E13"},
		"later season, counting on":    {numberedFiles(batch, 14, 20), two, "S02E01", "S02E07"},
		"later season, one too many":   {numberedFiles(batch, 1, 14), two, "", ""},
		"first season, whole series":   {numberedFiles(batch, 1, 26), one, "S01E01", "S02E13"},
		"first season, one too many":   {numberedFiles(batch, 1, 14), one, "S01E01", ""},
		"several seasons":              {numberedFiles(batch, 1, 26), all, "S01E01", "S02E13"},
		"several seasons, too many":    {numberedFiles(batch, 1, 27), all, "", ""},
		"several seasons, own folders": {numberedFiles(batch+"/Season 2", 4, 6), all, "S02E04", "S02E06"},
	} {
		names := harborWatch(batch, c.files, c.expected, all).names()
		first, last := matchedCode(names.match(c.files[0])), matchedCode(names.match(c.files[len(c.files)-1]))
		if first != c.first || last != c.last {
			t.Errorf("%s: %q to %q, want %q to %q", name, first, last, c.first, c.last)
		}
	}
}

// The user's own batch for one episode gives that episode, not the
// largest file.
func TestChosenEpisodeInNumberedBatch(t *testing.T) {
	one := seasonEpisodes(1, 13)
	files := numberedFiles("batch", 1, 13)
	names := harborWatch("", files, one[1:2], one).names()
	if f, ok := chosenEpisodeFile(files, names, one[1]); !ok || f.Path != files[1].Path {
		t.Errorf("chose %q, want %q", f.Path, files[1].Path)
	}
}

// Files may go by another title that the release gives.
func TestNumberAfterOtherTitle(t *testing.T) {
	one := seasonEpisodes(1, 3)
	files := []importer.File{{Path: "batch/[PIKA] Minato no Ban - 02 [1080p].mkv", Size: 1}, {Path: "batch/[PIKA] Minato no Ban - 03 [1080p].mkv", Size: 1}}
	names := harborWatch("[PIKA] Harbor Watch | Minato no Ban [1080p]", files, one, one).names()
	if got := matchedCode(names.match(files[0])); got != "S01E02" {
		t.Errorf("matched %q, want S01E02", got)
	}
}

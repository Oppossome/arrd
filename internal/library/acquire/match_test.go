package acquire

import (
	"slices"
	"strings"
	"testing"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/store/db"
)

// titledSeason is a first season of four titled episodes.
func titledSeason() []db.Episode {
	eps := seasonEpisodes(1, 4)
	for i, title := range []string{"Pilot", "Low Tide", "Fog Bank", "Salt & Rope"} {
		eps[i].Title = title
	}
	return eps
}

func filesNamed(names ...string) []importer.File {
	files := make([]importer.File, len(names))
	for i, n := range names {
		files[i] = importer.File{Path: "batch/" + n, Size: int64(i + 1)}
	}
	return files
}

func TestMatchFiles(t *testing.T) {
	const suggested = "?"
	have := "/tv/pilot.mkv"
	for name, c := range map[string]struct {
		files   []string
		have    bool // the first episode has a file
		want    []string
		toMatch int
	}{
		"numbers and titles agree": {
			files: []string{"Harbor Watch 01 - Pilot.mkv", "Harbor Watch 02 - Low Tide.mkv", "Harbor Watch 03 - Fog Bank.mkv", "Harbor Watch 04 - Salt and Rope.mkv"},
			want:  []string{"S01E01", "S01E02", "S01E03", "S01E04"},
		},
		"titles alone": {
			files: []string{"Harbor Watch - Fog Bank.mkv", "Pilot.mkv", "Harbor Watch - Low Tide.mkv", "Salt & Rope.mkv"},
			want:  []string{"S01E03", "S01E01", "S01E02", "S01E04"},
		},
		"a number and title that disagree": {
			files:   []string{"Harbor Watch 01 - Pilot.mkv", "Harbor Watch 02 - Fog Bank.mkv", "Harbor Watch 03 - Low Tide.mkv", "Harbor Watch 04.mkv"},
			want:    []string{"S01E01", suggested + "S01E03", suggested + "S01E02", "S01E04"},
			toMatch: 2,
		},
		"an unknown title is no objection": {
			files: []string{"Harbor Watch 01 - The First One.mkv", "Harbor Watch 02.mkv", "Harbor Watch 03.mkv", "Harbor Watch 04.mkv"},
			want:  []string{"S01E01", "S01E02", "S01E03", "S01E04"},
		},
		"a file without a number, one number skipped": {
			files:   []string{"Harbor Watch 01.mkv", "Harbor Watch 02.mkv", "Harbor Watch - Between.mkv", "Harbor Watch 04.mkv"},
			want:    []string{"S01E01", "S01E02", suggested + "S01E03", "S01E04"},
			toMatch: 1,
		},
		"extras are not asked about": {
			files: []string{"Harbor Watch 01.mkv", "Harbor Watch 02.mkv", "Harbor Watch 03.mkv", "Harbor Watch NCOP.mkv"},
			want:  []string{"S01E01", "S01E02", "S01E03", ""},
		},
		"a leftover file when nothing is missing": {
			files: []string{"Harbor Watch 01.mkv", "Harbor Watch 02.mkv", "Harbor Watch 03.mkv", "Harbor Watch 04.mkv", "Harbor Watch 05.mkv"},
			want:  []string{"S01E01", "S01E02", "S01E03", "S01E04", ""},
		},
		"two files for one episode": {
			files:   []string{"Harbor Watch 01.mkv", "Harbor Watch 02.mkv", "Harbor Watch 02v2.mkv"},
			want:    []string{"S01E01", "S01E02", "S01E02"},
			toMatch: 2,
		},
		"two files for an episode that keeps its file": {
			files: []string{"Harbor Watch 01.mkv", "Harbor Watch 01v2.mkv", "Harbor Watch 02.mkv"},
			have:  true,
			want:  []string{"S01E01", "S01E01", "S01E02"},
		},
		"nothing recognised": {
			files:   []string{"a.mkv", "b.mkv"},
			want:    []string{"", ""},
			toMatch: 2,
		},
	} {
		t.Run(name, func(t *testing.T) {
			eps := titledSeason()
			if c.have {
				eps[0].FilePath = &have
			}
			si := harborWatch("Harbor Watch", filesNamed(c.files...), eps, eps)
			matches := si.match(si.names())
			got := make([]string, len(matches))
			for i, m := range matches {
				got[i] = matchedCode(m)
				if m.suggested != nil {
					got[i] = suggested + episodeCode(*m.suggested)
				}
				if m.reason == "" {
					t.Errorf("%s: no reason given", m.file.Path)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("matches = %q, want %q", got, c.want)
			}
			if n := si.toMatch(matches); n != c.toMatch {
				t.Errorf("%d files to match, want %d", n, c.toMatch)
			}
		})
	}
}

func TestDescribeEpisodeThatKeepsItsFile(t *testing.T) {
	eps, have := titledSeason(), "/tv/pilot.mkv"
	eps[0].FilePath = &have
	si := harborWatch("Harbor Watch", filesNamed("Harbor Watch 01.mkv"), eps, eps)
	f := si.describe(si.match(si.names())[0])
	if !f.LeftOut || len(f.EpisodeIDs) != 0 || f.SuggestedEpisodeID == nil || *f.SuggestedEpisodeID != eps[0].ID || f.Reason != "You already have S01E01" {
		t.Errorf("file = %+v, want left out", f)
	}
	si.download.ReplaceExisting = true
	if f := si.describe(si.match(si.names())[0]); f.LeftOut || !slices.Equal(f.EpisodeIDs, []int64{eps[0].ID}) {
		t.Errorf("file = %+v, want matched since the download replaces files", f)
	}
}

func TestPlacePicks(t *testing.T) {
	eps := slices.Concat(seasonEpisodes(1, 2), seasonEpisodes(2, 1)) // ids 101, 102, 201
	old := "/tv/old.mkv"
	eps[0].FilePath = &old
	si := harborWatch("Harbor Watch", filesNamed("a.mkv", "b.mkv"), eps, eps)
	for name, c := range map[string]struct {
		picks []FilePick
		wrong string
	}{
		"none":              {nil, "at least one"},
		"unknown file":      {[]FilePick{{"batch/../b.mkv", []int64{101}}}, "not a video file"},
		"same file twice":   {[]FilePick{{"batch/a.mkv", []int64{101}}, {"batch/a.mkv", []int64{102}}}, "listed twice"},
		"shared episode":    {[]FilePick{{"batch/a.mkv", []int64{101}}, {"batch/b.mkv", []int64{101}}}, "S01E01"},
		"no episode":        {[]FilePick{{"batch/a.mkv", nil}}, "must be matched"},
		"not of the series": {[]FilePick{{"batch/a.mkv", []int64{999}}}, "must be matched"},
		"across seasons":    {[]FilePick{{"batch/a.mkv", []int64{102, 201}}}, "two seasons"},
	} {
		_, err := si.placePicks(c.picks)
		if _, ok := err.(*apperr.ValidationError); !ok || !strings.Contains(err.Error(), c.wrong) {
			t.Errorf("%s: %v, want a validation error about %q", name, err, c.wrong)
		}
	}
	files, err := si.placePicks([]FilePick{{"batch/b.mkv", []int64{101, 102}}})
	if err != nil || len(files) != 1 || !slices.Equal(files[0].episodeIDs, []int64{101, 102}) || !slices.Equal(files[0].replaces, []string{old}) {
		t.Errorf("files = %+v, %v; want both episodes, replacing the old file", files, err)
	}
}

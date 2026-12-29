package diskimport

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/library/settings"
)

func TestParseName(t *testing.T) {
	tests := []struct {
		name, title string
		year        int
		quality     string
	}{
		{"The Glass Orchard (1999)", "The Glass Orchard", 1999, ""},
		{"The.Glass.Orchard.1999.1080p.BluRay.x264-GRP", "The Glass Orchard", 1999, "Bluray-1080p"},
		{"The Glass Orchard (1999) [Bluray-1080p]", "The Glass Orchard", 1999, "Bluray-1080p"},
		{"Moth-Girl", "Moth-Girl", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseName(tt.name)
			if got.Title != tt.title || got.Year != tt.year || qualityOf(tt.name+".mkv") != tt.quality {
				t.Errorf("parseName = %q %d %q, want %q %d %q", got.Title, got.Year, qualityOf(tt.name+".mkv"), tt.title, tt.year, tt.quality)
			}
		})
	}
}

func file(path string, mib int64) importer.File {
	return importer.File{Path: filepath.FromSlash(path), Size: mib << 20}
}

func pathsOf(items []found) []string {
	var out []string
	for _, f := range items {
		out = append(out, f.path)
	}
	return out
}

func TestGroupMovies(t *testing.T) {
	root := settings.RootFolder{ID: 1, Path: "/m", MediaType: settings.MediaMovie}
	got := groupMovies(root, []importer.File{
		file("The Glass Orchard (1999)/orchard.cd.mkv", 60),
		file("The Glass Orchard (1999)/orchard.mkv", 900),
		file("The Glass Orchard (1999)/notes.txt", 900),
		file("Skyfarer Films/Skyfarer.2011.1080p.mkv", 500),
		file("Skyfarer Films/Skyfarer.Ascent.2013.1080p.mkv", 500),
		file("Paper Lanterns.mkv", 700),
		file("tiny.mkv", 1),
	})
	want := []string{"/m/The Glass Orchard (1999)", "/m/Skyfarer Films/Skyfarer.2011.1080p.mkv", "/m/Skyfarer Films/Skyfarer.Ascent.2013.1080p.mkv", "/m/Paper Lanterns.mkv"}
	if paths := pathsOf(got); !slices.Equal(paths, want) {
		t.Fatalf("movies = %q, want %q", paths, want)
	}
	if v := got[0].files; len(v) != 1 || v[0].path != "/m/The Glass Orchard (1999)/orchard.mkv" {
		t.Errorf("a folder's movie = %+v, want its largest video", v)
	}
}

func TestGroupShows(t *testing.T) {
	root := settings.RootFolder{ID: 2, Path: "/t", MediaType: settings.MediaTV}
	shows, unknown := groupShows(root, []importer.File{
		file("Harbor Watch/Season 1/Harbor Watch - S01E01-E02 - Pilot.mkv", 700),
		file("Harbor Watch/Season 1/Harbor Watch - S01E03.mkv", 700),
		file("Harbor Watch/Season 1/making of.mkv", 700),
		file("Lantern.Coast.S02E01.720p.mkv", 300),
		file("Lantern.Coast.S02E02.720p.mkv", 300),
	})
	if paths := pathsOf(shows); !slices.Equal(paths, []string{"/t/Harbor Watch", "/t/Lantern.Coast.S02E01.720p.mkv"}) {
		t.Fatalf("shows = %q", paths)
	}
	if n := shows[0].episodeCount(); n != 3 || shows[0].size() != 1400<<20 {
		t.Errorf("Harbor Watch = %d episodes, %d bytes; want 3 in two files", n, shows[0].size())
	}
	if n := shows[1].episodeCount(); n != 2 {
		t.Errorf("Lantern Coast = %d episodes, want both loose files", n)
	}
	if !slices.Equal(unknown, []string{"/t/Harbor Watch/Season 1/making of.mkv"}) {
		t.Errorf("unknown = %q", unknown)
	}
}

func TestListFiles(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{"A/a.mkv", "A/Extras/b.mkv", ".hidden/c.mkv", "downloads/d.mkv"} {
		if err := errors.Join(os.MkdirAll(filepath.Join(root, filepath.Dir(p)), 0o755), os.WriteFile(filepath.Join(root, p), nil, 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	// A link back to the root must not go round forever.
	if err := os.Symlink(root, filepath.Join(root, "A", "Extras", "loop")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "gone"), filepath.Join(root, "broken")); err != nil {
		t.Fatal(err)
	}
	var bad []string
	files := listFiles(root, []string{filepath.Join(root, "downloads")}, func(p string, _ error) { bad = append(bad, p) })
	if len(files) != 1 || files[0].Path != filepath.Join("A", "a.mkv") {
		t.Errorf("files = %+v, want only A/a.mkv", files)
	}
	if !slices.Equal(bad, []string{filepath.Join(root, "broken")}) {
		t.Errorf("unreadable = %q, want the broken link", bad)
	}
}

// The names arrd gives files must be readable when a library is scanned.
func TestReadsOwnNames(t *testing.T) {
	path := filepath.Join(
		importer.SeriesFolder("Harbor Watch", 2019), importer.SeasonFolder(0),
		importer.EpisodeFileName("Harbor Watch", 2019, 0, []int{2, 3}, "Low Tide", "WEBDL-1080p", ".mkv"))
	info, ok := episodesOf(path)
	if !ok || info.Season != 0 || !slices.Equal(info.Episodes, []int{2, 3}) || info.Title != "Harbor Watch" || info.Year != 2019 {
		t.Errorf("episodesOf(%q) = %+v, %v", path, info, ok)
	}
}

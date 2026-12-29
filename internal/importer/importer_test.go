package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPickMovieFile(t *testing.T) {
	files := []File{
		{"Movie/movie.nfo", 1 << 10},
		{"Movie/Sample/movie-sample.mkv", 100 << 20},
		{"Movie/movie.mkv", 4 << 30},
		{"Movie/extras/featurette.mkv", 300 << 20},
		{"Movie/tiny.mp4", 1 << 20},
	}
	got, err := PickMovieFile(files)
	if err != nil || got.Path != "Movie/movie.mkv" {
		t.Errorf("PickMovieFile = %+v, %v", got, err)
	}
	if _, err := PickMovieFile([]File{{"a.nfo", 1 << 30}, {"sample.mkv", 1 << 30}}); err == nil {
		t.Error("expected error with no usable video")
	}
}

func TestMovieFiles(t *testing.T) {
	files := []File{
		{"Pack/Skyfarer.2011.1080p.mkv", 4 << 30},
		{"Pack/Skyfarer.Ascent.2013.1080p.mkv", 5 << 30},
		{"Pack/Skyfarer.2011.1080p-sample.mkv", 100 << 20},
		{"Pack/info.nfo", 1 << 10},
		{"Pack/tiny.mp4", 1 << 20},
	}
	got := MovieFiles(files)
	if len(got) != 2 || got[0].Path != files[0].Path || got[1].Path != files[1].Path {
		t.Errorf("MovieFiles = %+v", got)
	}
}

func TestNames(t *testing.T) {
	if got := MovieFolder("Agent Zero: Part / One?", 2018); got != "Agent Zero- Part  One (2018)" {
		t.Errorf("MovieFolder = %q", got)
	}
	if got := MovieFileName("The Glass Orchard", 1999, "Bluray-1080p", ".MKV"); got != "The Glass Orchard (1999) [Bluray-1080p].mkv" {
		t.Errorf("MovieFileName = %q", got)
	}
	if got := MovieFolder("Untitled", 0); got != "Untitled" {
		t.Errorf("MovieFolder no year = %q", got)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTransferModes(t *testing.T) {
	dir := t.TempDir()
	for _, mode := range []Mode{ModeHardlink, ModeCopy, ModeMove} {
		t.Run(string(mode), func(t *testing.T) {
			src := filepath.Join(dir, string(mode), "src.mkv")
			dst := filepath.Join(dir, string(mode), "lib", "Movie (2000)", "dst.mkv")
			writeFile(t, src, "data")

			res, err := Transfer(src, dst, mode)
			if err != nil {
				t.Fatal(err)
			}
			if res.Method != mode {
				t.Errorf("method = %s, want %s (same filesystem)", res.Method, mode)
			}
			if b, err := os.ReadFile(dst); err != nil || string(b) != "data" {
				t.Errorf("dst = %q, %v", b, err)
			}
			_, srcErr := os.Stat(src)
			if mode == ModeMove && !os.IsNotExist(srcErr) {
				t.Error("move left the source in place")
			}
			if mode != ModeMove && srcErr != nil {
				t.Errorf("%s removed the source: %v", mode, srcErr)
			}
			if mode == ModeHardlink {
				si, _ := os.Stat(src)
				di, _ := os.Stat(dst)
				if !os.SameFile(si, di) {
					t.Error("hardlink produced a separate file")
				}
				// Re-running is a no-op.
				if _, err := Transfer(src, dst, mode); err != nil {
					t.Errorf("repeat hardlink import: %v", err)
				}
			}
		})
	}
}

func TestTransferRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.mkv"), filepath.Join(dir, "b.mkv")
	writeFile(t, src, "new")
	writeFile(t, dst, "existing")
	if _, err := Transfer(src, dst, ModeCopy); err == nil {
		t.Fatal("Transfer overwrote an existing file")
	}
	if b, _ := os.ReadFile(dst); string(b) != "existing" {
		t.Error("existing file was modified")
	}
	if _, err := Transfer(src, filepath.Join(dir, "c.mkv"), "symlink"); err == nil {
		t.Error("unknown mode accepted")
	}
}

func TestCheckWritableDir(t *testing.T) {
	dir := t.TempDir()
	if err := CheckWritableDir(dir); err != nil {
		t.Errorf("temp dir: %v", err)
	}
	if err := CheckWritableDir("relative/path"); err == nil {
		t.Error("relative path accepted")
	}
	if err := CheckWritableDir(filepath.Join(dir, "missing")); err == nil {
		t.Error("missing dir accepted")
	}
	file := filepath.Join(dir, "f")
	writeFile(t, file, "")
	if err := CheckWritableDir(file); err == nil {
		t.Error("file accepted as dir")
	}
	ro := filepath.Join(dir, "ro")
	if err := os.Mkdir(ro, 0o555); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 { // root ignores permissions
		if err := CheckWritableDir(ro); err == nil {
			t.Error("read-only dir accepted")
		}
	}
	same, err := SameFilesystem(dir, ro)
	if err != nil || !same {
		t.Errorf("SameFilesystem = %v, %v", same, err)
	}
}

func TestTVNames(t *testing.T) {
	if got := EpisodeFileName("Harbor Watch", 2019, 1, []int{2}, "Low Tide?", "WEBDL-1080p", ".MKV"); got != "Harbor Watch (2019) - S01E02 - Low Tide [WEBDL-1080p].mkv" {
		t.Errorf("single = %q", got)
	}
	if got := EpisodeFileName("Harbor Watch", 0, 1, []int{2, 3}, "", "HDTV-720p", ".mkv"); got != "Harbor Watch - S01E02-E03 [HDTV-720p].mkv" {
		t.Errorf("multi = %q", got)
	}
	if SeasonFolder(3) != "Season 03" || SeasonFolder(0) != "Season 00" {
		t.Error("season folder")
	}
	files := VideoFiles([]File{{"a/ep1.mkv", 300 << 20}, {"a/Sample/ep1.mkv", 30 << 20}, {"a/ep1.nfo", 1}, {"a/tiny.mkv", 1 << 20}})
	if len(files) != 1 || files[0].Path != "a/ep1.mkv" {
		t.Errorf("VideoFiles = %+v", files)
	}
}

func TestReplace(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			return err.Error()
		}
		return string(b)
	}
	for _, mode := range []Mode{ModeHardlink, ModeCopy, ModeMove} {
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "new.mkv"), filepath.Join(dir, "library.mkv")
		tmp := dst + replacementSuffix
		for path, body := range map[string]string{src: "new", dst: "old", tmp: "left over"} {
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := Replace(src, dst, mode); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if got := read(dst); got != "new" {
			t.Errorf("%s: destination holds %q", mode, got)
		}
		if _, err := os.Stat(tmp); !os.IsNotExist(err) {
			t.Errorf("%s: temporary file left behind", mode)
		}
	}

	// A failure leaves the old file alone.
	dir := t.TempDir()
	dst := filepath.Join(dir, "library.mkv")
	if err := os.WriteFile(dst, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Replace(filepath.Join(dir, "missing.mkv"), dst, ModeCopy); err == nil || read(dst) != "old" {
		t.Errorf("missing source: err %v, destination %q", err, read(dst))
	}
	// A move interrupted before the rename is finished, not lost.
	if err := os.WriteFile(dst+replacementSuffix, []byte("moved"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Replace(filepath.Join(dir, "missing.mkv"), dst, ModeMove); err != nil || read(dst) != "moved" {
		t.Errorf("interrupted move: err %v, destination %q", err, read(dst))
	}
}

func TestLongNames(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("Lantern ", 60))
	wide := strings.Repeat("灯", 120) // 3 bytes each, no spaces
	const quality, ext = "Bluray-1080p", ".mkv"

	for name, tc := range map[string]struct {
		got, prefix, suffix string
		limit               int
	}{
		"episode title":      {EpisodeFileName("Harbor Watch", 2019, 1, []int{10}, long, quality, ext), "Harbor Watch (2019) - S01E10 - Lantern ", "Lantern [Bluray-1080p].mkv", maxFileNameBytes},
		"wide episode title": {EpisodeFileName("Harbor Watch", 2019, 1, []int{10}, wide, quality, ext), "Harbor Watch (2019) - S01E10 - 灯", "灯 [Bluray-1080p].mkv", maxFileNameBytes},
		"both titles":        {EpisodeFileName(long, 2019, 1, []int{2, 3}, long, quality, ext), "Lantern ", "Lantern [Bluray-1080p].mkv", maxFileNameBytes},
		"movie folder":       {MovieFolder(long, 1999), "Lantern ", "Lantern (1999)", maxTitleBytes + len(" (1999)")},
		"wide series folder": {SeriesFolder(wide, 1999), "灯", "灯 (1999)", maxTitleBytes + len(" (1999)")},
	} {
		if len(tc.got) > tc.limit || len(tc.got) < tc.limit-20 {
			t.Errorf("%s: %d bytes, want just under %d", name, len(tc.got), tc.limit)
		}
		if !utf8.ValidString(tc.got) || !strings.HasPrefix(tc.got, tc.prefix) || !strings.HasSuffix(tc.got, tc.suffix) {
			t.Errorf("%s = %q", name, tc.got)
		}
	}

	if got, want := MovieFileName(long, 1999, quality, ext), MovieFolder(long, 1999)+" [Bluray-1080p].mkv"; got != want || len(got) > maxFileNameBytes {
		t.Errorf("movie file = %q, want %q", got, want)
	}
}

func TestShorten(t *testing.T) {
	for _, tc := range []struct {
		in    string
		limit int
		want  string
	}{
		{"Low Tide", 8, "Low Tide"},
		{"Low Tide Rising", 8, "Low Tide"},
		{"Low Tide Rising", 11, "Low Tide"},
		{"Low Tide... Rising", 11, "Low Tide"},
		{"A Lighthousekeeper", 8, "A Lighth"},
		{"灯灯", 5, "灯"},
		{"Low Tide", 0, ""},
		{"Low Tide", -3, ""},
	} {
		if got := shorten(tc.in, tc.limit); got != tc.want {
			t.Errorf("shorten(%q, %d) = %q, want %q", tc.in, tc.limit, got, tc.want)
		}
	}
}

// The longest names must work on a real filesystem, temporary names included.
func TestLongNamesImport(t *testing.T) {
	for _, mode := range []Mode{ModeHardlink, ModeCopy, ModeMove} {
		dir := t.TempDir()
		src := filepath.Join(dir, "new.mkv")
		title := strings.Repeat("x", 300)
		name := EpisodeFileName("Harbor Watch", 2020, 1, []int{10}, title, "Bluray-1080p", ".mkv")
		if len(name) != maxFileNameBytes {
			t.Fatalf("name is %d bytes, want %d", len(name), maxFileNameBytes)
		}
		dst := filepath.Join(dir, SeriesFolder(title, 2020), name)
		for _, place := range []func(string, string, Mode) (Result, error){Transfer, Replace} {
			writeFile(t, src, "new")
			if _, err := place(src, dst, mode); err != nil {
				t.Errorf("%s: %v", mode, err)
			}
			if err := os.RemoveAll(filepath.Dir(dst)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

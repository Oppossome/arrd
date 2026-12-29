// Package importer moves finished downloads into the media library.
package importer

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"generic-arr-project/internal/closer"
)

// Mode is how files get from the download dir into the library.
type Mode string

const (
	ModeHardlink Mode = "hardlink" // falls back to copy across filesystems
	ModeCopy     Mode = "copy"
	ModeMove     Mode = "move" // stops seeding
)

// Valid reports whether m is a known mode.
func (m Mode) Valid() bool { return m == ModeHardlink || m == ModeCopy || m == ModeMove }

// File is a file inside a download, relative to the download's directory.
type File struct {
	Path string
	Size int64
}

var videoExts = map[string]bool{".mkv": true, ".mp4": true, ".avi": true, ".m4v": true, ".ts": true, ".wmv": true, ".mov": true}

// minMovieSize skips samples and extras.
const minMovieSize = 50 << 20

// MovieFiles returns the video files that may be movies: at least 50 MiB
// and not named as a sample.
func MovieFiles(files []File) []File {
	var out []File
	for _, f := range files {
		if !videoExts[strings.ToLower(filepath.Ext(f.Path))] {
			continue
		}
		if strings.Contains(strings.ToLower(filepath.Base(f.Path)), "sample") || f.Size < minMovieSize {
			continue
		}
		out = append(out, f)
	}
	return out
}

// PickMovieFile returns the main feature: the largest video file that is
// not a sample.
func PickMovieFile(files []File) (File, error) {
	var best File
	for _, f := range MovieFiles(files) {
		if f.Size > best.Size {
			best = f
		}
	}
	if best.Path == "" {
		return File{}, errors.New("no video file of at least 50 MiB in download")
	}
	return best, nil
}

// MovieFolder is "Title (Year)" with characters illegal on common
// filesystems removed. A title too long for a folder name is shortened.
func MovieFolder(title string, year int) string {
	return fitName(title, yearSuffix(year), maxNameBytes)
}

// MovieFileName is "Title (Year) [Quality].ext". A title too long for a file
// name is shortened.
func MovieFileName(title string, year int, quality, ext string) string {
	return fitName(title, yearSuffix(year)+fileSuffix(quality, ext), maxFileNameBytes)
}

func yearSuffix(year int) string {
	if year <= 0 {
		return ""
	}
	return fmt.Sprintf(" (%d)", year)
}

func fileSuffix(quality, ext string) string {
	return fmt.Sprintf(" [%s]%s", SanitizeName(quality), strings.ToLower(ext))
}

const (
	// maxNameBytes is the longest file or folder name Linux filesystems take.
	maxNameBytes = 255
	// maxFileNameBytes leaves room for the temporary names of Replace and
	// copyFile, which may both apply.
	maxFileNameBytes = maxNameBytes - len(replacementSuffix) - len(partialSuffix)
)

// fitName is the sanitized title followed by suffix, the title shortened so
// that both fit in limit bytes.
func fitName(title, suffix string, limit int) string {
	return shorten(SanitizeName(title), limit-len(suffix)) + suffix
}

// shorten cuts s to at most limit bytes, after a whole word unless that
// would lose more than half of it.
func shorten(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	end := max(limit, 0)
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	if space := strings.LastIndexByte(s[:end+1], ' '); space > end/2 {
		end = space
	}
	return strings.TrimRight(s[:end], ". ")
}

// SanitizeName removes path separators and characters that Windows/SMB
// shares reject, and trims trailing dots and spaces.
func SanitizeName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', '?', '*', '"', '<', '>', '|':
			return -1
		case ':':
			return '-'
		}
		if r < 32 {
			return -1
		}
		return r
	}, s)
	return strings.TrimRight(strings.TrimSpace(s), ". ")
}

// Result describes what Transfer did.
type Result struct {
	// Method is the method actually used; a hardlink request may end up as
	// a copy when source and destination are on different filesystems.
	Method Mode
}

// Transfer places src at dst using mode. It is idempotent: if dst already is
// src (same inode) it succeeds without doing anything. Any other existing
// dst is an error; it never overwrites.
func Transfer(src, dst string, mode Mode) (Result, error) {
	if !mode.Valid() {
		return Result{}, fmt.Errorf("unknown import mode %q", mode)
	}
	srcInfo, err := os.Stat(src)
	if err != nil {
		return Result{}, fmt.Errorf("import source: %w", err)
	}
	if dstInfo, err := os.Stat(dst); err == nil {
		if os.SameFile(srcInfo, dstInfo) {
			return Result{Method: mode}, nil
		}
		return Result{}, fmt.Errorf("import destination %q already exists", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return Result{}, fmt.Errorf("create library folder: %w", err)
	}

	switch mode {
	case ModeHardlink:
		err := os.Link(src, dst)
		if err == nil {
			return Result{Method: ModeHardlink}, nil
		}
		if !isCrossDevice(err) {
			return Result{}, fmt.Errorf("hardlink: %w", err)
		}
		if err := copyFile(src, dst); err != nil {
			return Result{}, err
		}
		return Result{Method: ModeCopy}, nil
	case ModeMove:
		err := os.Rename(src, dst)
		if err == nil {
			return Result{Method: ModeMove}, nil
		}
		if !isCrossDevice(err) {
			return Result{}, fmt.Errorf("move: %w", err)
		}
		if err := copyFile(src, dst); err != nil {
			return Result{}, err
		}
		if err := os.Remove(src); err != nil {
			return Result{}, fmt.Errorf("move: remove source after copy: %w", err)
		}
		return Result{Method: ModeMove}, nil
	default: // ModeCopy
		if err := copyFile(src, dst); err != nil {
			return Result{}, err
		}
		return Result{Method: ModeCopy}, nil
	}
}

// replacementSuffix names a new file until it takes the place of dst.
const replacementSuffix = ".arrd-new"

// partialSuffix names a copy until it is complete.
const partialSuffix = ".arrd-partial"

// Replace places src at dst like Transfer, but takes the place of a file
// already there. The new file is complete before it is renamed over the old
// one, so a failure leaves the old file as it was. Callers must know that
// the file at dst is theirs to replace.
func Replace(src, dst string, mode Mode) (Result, error) {
	srcInfo, srcErr := os.Stat(src)
	if srcErr == nil {
		if dstInfo, err := os.Stat(dst); err == nil && os.SameFile(srcInfo, dstInfo) {
			return Result{Method: mode}, nil
		}
	}
	tmp := dst + replacementSuffix
	res := Result{Method: mode}
	if _, err := os.Stat(tmp); err != nil || srcErr == nil {
		// Without src, a leftover tmp is an interrupted move's only copy.
		if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
			return Result{}, fmt.Errorf("replace: %w", err)
		}
		if res, err = Transfer(src, tmp, mode); err != nil {
			return Result{}, err
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		return Result{}, fmt.Errorf("replace: %w", err)
	}
	return res, nil
}

// copyFile copies via a temporary name so a crash never leaves a partial
// file at dst.
func copyFile(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	defer closer.Join(&err, in)
	tmp := dst + partialSuffix
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	if _, err := io.Copy(out, in); err != nil {
		return errors.Join(fmt.Errorf("copy: %w", err), out.Close(), os.Remove(tmp))
	}
	if err := out.Close(); err != nil {
		return errors.Join(fmt.Errorf("copy: %w", err), os.Remove(tmp))
	}
	if err := os.Rename(tmp, dst); err != nil {
		return errors.Join(fmt.Errorf("copy: %w", err), os.Remove(tmp))
	}
	return nil
}

// minEpisodeSize skips samples and extras in TV downloads.
const minEpisodeSize = 20 << 20

// VideoFiles returns the non-sample video files of at least 20 MiB, for
// TV downloads where every episode file is wanted.
func VideoFiles(files []File) []File {
	var out []File
	for _, f := range files {
		if !videoExts[strings.ToLower(filepath.Ext(f.Path))] || f.Size < minEpisodeSize {
			continue
		}
		if strings.Contains(strings.ToLower(f.Path), "sample") {
			continue
		}
		out = append(out, f)
	}
	return out
}

// SeriesFolder is "Title (Year)", like MovieFolder.
func SeriesFolder(title string, year int) string { return MovieFolder(title, year) }

// SeasonFolder is "Season 01", or "Specials" for season 0.
func SeasonFolder(season int) string {
	if season == 0 {
		return "Specials"
	}
	return fmt.Sprintf("Season %02d", season)
}

// EpisodeFileName is "Series - S01E02 - Title [Quality].ext"; several
// episodes become "S01E02-E03". An empty episode title is left out.
// Titles too long for a file name are shortened, the episode's first.
func EpisodeFileName(series string, season int, episodes []int, episodeTitle, quality, ext string) string {
	tag := fmt.Sprintf("S%02dE%02d", season, episodes[0])
	if len(episodes) > 1 {
		tag += fmt.Sprintf("-E%02d", episodes[len(episodes)-1])
	}
	suffix := fileSuffix(quality, ext)
	name := fitName(series, " - "+tag, maxFileNameBytes-len(suffix))
	const separator = " - "
	if t := shorten(SanitizeName(episodeTitle), maxFileNameBytes-len(name+separator+suffix)); t != "" {
		name += separator + t
	}
	return name + suffix
}

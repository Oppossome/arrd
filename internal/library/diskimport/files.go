package diskimport

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/library/settings"
	"generic-arr-project/internal/release"
)

// maxDepth bounds how deep folders are searched; it also ends symlink loops.
const maxDepth = 6

// extrasFolders hold bonus material, not movies or episodes.
var extrasFolders = map[string]bool{
	"extras": true, "featurettes": true, "behind the scenes": true, "deleted scenes": true, "interviews": true,
	"scenes": true, "shorts": true, "trailers": true, "sample": true, "samples": true, "other": true,
	"@eadir": true, "#recycle": true, "$recycle.bin": true, "lost+found": true,
}

// found is a title's files on disk.
type found struct {
	mediaType settings.MediaType
	rootID    int64
	path      string // absolute; the title's folder, or its file
	names     []string
	files     []videoFile
}

// videoFile is one video, and the episodes its name says it holds.
type videoFile struct {
	path     string // absolute
	size     int64
	season   int
	episodes []int
}

func (f found) size() int64 {
	var total int64
	for _, v := range f.files {
		total += v.size
	}
	return total
}

func (f found) episodeCount() int {
	type key struct{ season, episode int }
	seen := map[key]bool{}
	for _, v := range f.files {
		for _, e := range v.episodes {
			seen[key{v.season, e}] = true
		}
	}
	return len(seen)
}

// listFiles lists the files under root, relative to it, following
// symlinks. Hidden, extras and skipped folders are left out. unreadable is
// called for each folder that cannot be read.
func listFiles(root string, skip []string, unreadable func(path string, err error)) []importer.File {
	var files []importer.File
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			unreadable(filepath.Join(root, dir), err)
			return
		}
		for _, e := range entries {
			rel := filepath.Join(dir, e.Name())
			abs := filepath.Join(root, rel)
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			info, err := os.Stat(abs)
			if err != nil {
				unreadable(abs, err)
				continue
			}
			switch {
			case info.IsDir():
				if depth < maxDepth && !extrasFolders[strings.ToLower(e.Name())] && !slices.Contains(skip, abs) {
					walk(rel, depth+1)
				}
			case info.Mode().IsRegular():
				files = append(files, importer.File{Path: rel, Size: info.Size()})
			}
		}
	}
	walk("", 0)
	return files
}

// groupMovies sorts a movie folder's files into movies. A folder is one
// movie, whose largest video counts, unless its files have different titles
// and none is the folder's own.
func groupMovies(root settings.RootFolder, files []importer.File) []found {
	byDir, dirs := byFolder(importer.MovieFiles(files), filepath.Dir)
	var out []found
	for _, dir := range dirs {
		videos := byDir[dir]
		if dir != "." && isOneMovie(filepath.Base(dir), videos) {
			best := slices.MaxFunc(videos, func(a, b importer.File) int { return int(min(max(a.Size-b.Size, -1), 1)) })
			names := append([]string{filepath.Base(dir), stem(best.Path)}, parents(filepath.Dir(dir))...)
			out = append(out, movieFound(root, filepath.Join(root.Path, dir), names, best))
			continue
		}
		for _, v := range videos {
			names := append([]string{stem(v.Path)}, parents(dir)...)
			out = append(out, movieFound(root, filepath.Join(root.Path, v.Path), names, v))
		}
	}
	return out
}

func movieFound(root settings.RootFolder, path string, names []string, v importer.File) found {
	return found{
		mediaType: settings.MediaMovie, rootID: root.ID, path: path, names: names,
		files: []videoFile{{path: filepath.Join(root.Path, v.Path), size: v.Size}},
	}
}

func isOneMovie(folder string, videos []importer.File) bool {
	info := parseName(folder)
	if len(videos) == 1 || info.Year > 0 {
		return true
	}
	titles := map[string]bool{}
	for _, v := range videos {
		titles[release.NormalizeTitle(parseName(stem(v.Path)).Title)] = true
	}
	return len(titles) == 1 || titles[release.NormalizeTitle(info.Title)]
}

// groupShows sorts a TV folder's files into shows: one per top folder, and
// one per title for files that are in none. Files that name no episode are
// returned as unknown.
func groupShows(root settings.RootFolder, files []importer.File) (shows []found, unknown []string) {
	byShow, keys := byFolder(importer.VideoFiles(files), func(path string) string {
		if top, _, nested := strings.Cut(path, string(filepath.Separator)); nested {
			return top
		}
		return string(filepath.Separator) + release.NormalizeTitle(parseName(stem(path)).Title)
	})
	for _, key := range keys {
		videos := byShow[key]
		loose := strings.HasPrefix(key, string(filepath.Separator))
		show := found{mediaType: settings.MediaTV, rootID: root.ID, path: filepath.Join(root.Path, key), names: []string{key}}
		if loose {
			show.path = filepath.Join(root.Path, videos[0].Path)
			show.names = []string{stem(videos[0].Path)}
		}
		for _, v := range videos {
			info, ok := episodesOf(v.Path)
			if !ok {
				unknown = append(unknown, filepath.Join(root.Path, v.Path))
				continue
			}
			show.files = append(show.files, videoFile{
				path: filepath.Join(root.Path, v.Path), size: v.Size, season: info.Season, episodes: info.Episodes,
			})
		}
		if len(show.files) > 0 {
			shows = append(shows, show)
		}
	}
	return shows, unknown
}

// episodesOf reads the season and episodes a file holds from its name, or
// else from the folders it is in.
func episodesOf(path string) (release.Info, bool) {
	for _, name := range append([]string{stem(path)}, parents(filepath.Dir(path))...) {
		if info := release.Parse(name); info.IsTV && !info.SeasonPack && len(info.Episodes) > 0 {
			return info, true
		}
	}
	return release.Info{}, false
}

// byFolder groups files by key, with the keys in order of appearance.
func byFolder(files []importer.File, key func(path string) string) (map[string][]importer.File, []string) {
	groups := map[string][]importer.File{}
	var order []string
	for _, f := range files {
		k := key(f.Path)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], f)
	}
	return groups, order
}

// parents lists the folder names in a relative dir, innermost first.
func parents(dir string) []string {
	if dir == "." || dir == "" {
		return nil
	}
	names := strings.Split(dir, string(filepath.Separator))
	slices.Reverse(names)
	return names
}

// stem is a file's name without its extension.
func stem(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// hyphenatedQuality is a quality as media managers write it in file names,
// arrd included: "[Bluray-1080p]". Release names never join the two.
var hyphenatedQuality = regexp.MustCompile(`(?i)\b(bluray|webdl|webrip|hdtv|dvd|remux)-(\d{3,4}p)\b`)

// parseName reads a file or folder name, which may be a release name or a
// plain title.
func parseName(name string) release.Info {
	name = hyphenatedQuality.ReplaceAllString(name, "$1 $2")
	info := release.Parse(name)
	if info.Resolution == 0 && info.Source == release.SourceUnknown && info.Codec == "" && !info.IsTV {
		// Not a release name, so what follows the last hyphen is part of
		// the title rather than a group. Brackets at the end say so.
		info = release.Parse(name + " ()")
	}
	return info
}

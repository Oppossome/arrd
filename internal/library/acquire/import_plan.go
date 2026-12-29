package acquire

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/release"
	"generic-arr-project/internal/store/db"
)

// rootPaths caches root folder paths by id during one import.
type rootPaths struct {
	s     *Service
	paths map[int64]string
}

func (rp *rootPaths) get(ctx context.Context, id int64) (string, error) {
	if p, ok := rp.paths[id]; ok {
		return p, nil
	}
	row, err := rp.s.store.GetRootFolder(ctx, id)
	if err != nil {
		return "", apperr.NotFound(err, "root folder", id)
	}
	if rp.paths == nil {
		rp.paths = map[int64]string{}
	}
	rp.paths[id] = row.Path
	return row.Path, nil
}

// planMovies picks the file for each expected movie. A single movie takes
// the largest video file whatever its name. A pack's files are matched to
// movies by the title and year in their names or folders, the largest file
// winning. Movies that have a file keep it unless r replaces files.
func (s *Service) planMovies(ctx context.Context, r db.Download, files []importer.File, movies []db.Movie) (importPlan, error) {
	roots := rootPaths{s: s}
	place := func(m db.Movie, f importer.File) (fileImport, error) {
		root, err := roots.get(ctx, m.RootFolderID)
		if err != nil {
			return fileImport{}, err
		}
		p := fileImport{
			src:  filepath.Join(r.CompleteDir, f.Path),
			dst:  filepath.Join(root, importer.MovieFolder(m.Title, int(m.Year)), importer.MovieFileName(m.Title, int(m.Year), r.Quality, filepath.Ext(f.Path))),
			size: f.Size, movieID: m.ID,
		}
		if m.FilePath != nil {
			p.replaces = []string{*m.FilePath}
		}
		return p, nil
	}
	keepsFile := func(m db.Movie) bool { return m.FilePath != nil && !r.ReplaceExisting }

	if len(movies) == 1 {
		pick, err := importer.PickMovieFile(files)
		if err != nil {
			return importPlan{}, badRelease("no usable video: %v", err)
		}
		if keepsFile(movies[0]) {
			return importPlan{have: true}, nil
		}
		p, err := place(movies[0], pick)
		return importPlan{files: []fileImport{p}}, err
	}

	byMovie := map[int64]fileImport{}
	var order []int64
	var plan importPlan
	videos := importer.MovieFiles(files)
	if len(videos) == 0 {
		return importPlan{}, badRelease("no usable video: no video file of at least 50 MiB in download")
	}
	for _, f := range videos {
		movie, ok := movieForFile(f.Path, movies)
		if !ok {
			plan.skipped = append(plan.skipped, fmt.Sprintf("%s: matches no expected movie", f.Path))
			continue
		}
		if keepsFile(movie) {
			plan.have = true
			continue
		}
		prev, seen := byMovie[movie.ID]
		if seen && prev.size >= f.Size {
			continue
		}
		p, err := place(movie, f)
		if err != nil {
			return importPlan{}, err
		}
		if !seen {
			order = append(order, movie.ID)
		}
		byMovie[movie.ID] = p
	}
	for _, id := range order {
		plan.files = append(plan.files, byMovie[id])
	}
	return plan, nil
}

// seriesImport is what a finished TV download's files are matched against.
type seriesImport struct {
	download db.Download
	series   db.Series
	root     string
	expected []db.Episode    // what the download is meant to contain
	all      []db.Episode    // the series' episodes
	videos   []importer.File // the files that may be episodes
}

func (s *Service) loadSeriesImport(ctx context.Context, r db.Download, files []importer.File, expected []db.Episode) (seriesImport, error) {
	seriesID := expected[0].SeriesID
	series, err := s.store.GetSeries(ctx, seriesID)
	if err != nil {
		return seriesImport{}, apperr.NotFound(err, "series", seriesID)
	}
	roots := rootPaths{s: s}
	root, err := roots.get(ctx, series.RootFolderID)
	if err != nil {
		return seriesImport{}, err
	}
	all, err := s.store.ListEpisodes(ctx, seriesID)
	if err != nil {
		return seriesImport{}, fmt.Errorf("list episodes: %w", err)
	}
	return seriesImport{download: r, series: series, root: root, expected: expected, all: all, videos: importer.VideoFiles(files)}, nil
}

// keeps reports whether e has a file that the download may not replace.
func (si seriesImport) keeps(e db.Episode) bool {
	expected := slices.ContainsFunc(si.expected, func(x db.Episode) bool { return x.ID == e.ID })
	replaceable := si.download.ReplaceExisting && expected
	return e.FilePath != nil && !replaceable
}

// planEpisodes places each video file in its series' season folder, as the
// episodes it is matched to. The user's own release for one episode is that
// episode whatever its name, and so is the only video of a release whose
// name has no season or episode. Episodes that have a file keep it, unless
// the download replaces files and is expected to contain them.
func planEpisodes(si seriesImport) (importPlan, error) {
	if len(si.videos) == 0 {
		return importPlan{}, badRelease("no usable video: no video file of at least 20 MiB in download")
	}
	names := si.names()
	trustChoice := isOwn(si.download) || !names.release.IsTV && len(si.videos) == 1
	if trustChoice && len(si.expected) == 1 {
		if f, ok := chosenEpisodeFile(si.videos, names, si.expected[0]); ok {
			return si.place([]fileMatch{{file: f, episodes: si.expected}}), nil
		}
	}
	matches := si.match(names)
	plan := si.place(matches)
	plan.toMatch, plan.videos = si.toMatch(matches), len(si.videos)
	return plan, nil
}

// place plans the import of the matched files that bring in an episode.
func (si seriesImport) place(matches []fileMatch) importPlan {
	var plan importPlan
	for _, m := range matches {
		if len(m.episodes) == 0 {
			plan.skipped = append(plan.skipped, fmt.Sprintf("%s: %s", m.file.Path, m.reason))
			continue
		}
		if p := si.episodeImport(m.file, m.episodes, si.keeps); len(p.episodeIDs) > 0 {
			plan.files = append(plan.files, p)
		} else {
			plan.have = true
		}
	}
	return plan
}

// episodeImport places a file that holds eps, for those of them that do not
// keep the file they have.
func (si seriesImport) episodeImport(f importer.File, eps []db.Episode, keeps func(db.Episode) bool) fileImport {
	season := int(eps[0].Season)
	numbers := make([]int, len(eps))
	p := fileImport{src: filepath.Join(si.download.CompleteDir, f.Path), size: f.Size}
	for i, e := range eps {
		numbers[i] = int(e.Episode)
		if keeps(e) {
			continue
		}
		p.episodeIDs = append(p.episodeIDs, e.ID)
		if e.FilePath != nil && !slices.Contains(p.replaces, *e.FilePath) {
			p.replaces = append(p.replaces, *e.FilePath)
		}
	}
	p.dst = filepath.Join(si.root,
		importer.SeriesFolder(si.series.Title, int(si.series.Year)),
		importer.SeasonFolder(season),
		importer.EpisodeFileName(si.series.Title, int(si.series.Year), season, numbers, eps[0].Title, si.download.Quality, filepath.Ext(f.Path)))
	return p
}

// chosenEpisodeFile picks the file holding the episode the user chose for
// their own release: the only video, else the largest one named as that
// episode, else the largest one that may be any episode.
func chosenEpisodeFile(videos []importer.File, names episodeNames, chosen db.Episode) (importer.File, bool) {
	if len(videos) == 1 {
		return videos[0], true
	}
	var named, unnamed importer.File
	for _, f := range videos {
		m := names.match(f)
		switch {
		case slices.ContainsFunc(m.episodes, func(e db.Episode) bool { return e.Season == chosen.Season && e.Episode == chosen.Episode }):
			if f.Size > named.Size {
				named = f
			}
		case len(m.episodes) == 0 && !m.numbered() && !m.leftOut && f.Size > unnamed.Size:
			unnamed = f
		}
	}
	if named.Path != "" {
		return named, true
	}
	return unnamed, unnamed.Path != ""
}

// movieForFile finds the expected movie a file holds, from its name, then
// its folders (innermost first).
func movieForFile(path string, expected []db.Movie) (db.Movie, bool) {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if m, ok := matchMovie(release.Parse(parts[i]), expected); ok {
			return m, true
		}
	}
	return db.Movie{}, false
}

// matchMovie finds the movie a parsed name refers to: same title (or
// original title) and a year within one of the movie's. A name without a
// year matches only if exactly one movie has that title.
func matchMovie(info release.Info, movies []db.Movie) (db.Movie, bool) {
	var found []db.Movie
	for _, m := range movies {
		if !release.MatchesMovieTitle(info, movieTargetOf(m)) {
			continue
		}
		if info.Year != 0 && m.Year != 0 && (info.Year < int(m.Year)-1 || info.Year > int(m.Year)+1) {
			continue
		}
		found = append(found, m)
	}
	if len(found) != 1 {
		return db.Movie{}, false
	}
	return found[0], true
}

// movieLabel is "Title (Year)", or the title alone if the year is unknown.
func movieLabel(m db.Movie) string {
	if m.Year > 0 {
		return fmt.Sprintf("%s (%d)", m.Title, m.Year)
	}
	return m.Title
}

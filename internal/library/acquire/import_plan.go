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

// planEpisodes maps each video file to episodes by its name, and places it
// in its series' season folder. The user's own release for one episode is
// that episode whatever its name, and so is the only video of a release
// whose name has no season or episode. Episodes that have a file keep it,
// unless r replaces files and is expected to contain them.
func (s *Service) planEpisodes(ctx context.Context, r db.Download, files []importer.File, expected []db.Episode) (importPlan, error) {
	seriesID := expected[0].SeriesID
	series, err := s.store.GetSeries(ctx, seriesID)
	if err != nil {
		return importPlan{}, apperr.NotFound(err, "series", seriesID)
	}
	roots := rootPaths{s: s}
	root, err := roots.get(ctx, series.RootFolderID)
	if err != nil {
		return importPlan{}, err
	}
	all, err := s.store.ListEpisodes(ctx, seriesID)
	if err != nil {
		return importPlan{}, fmt.Errorf("list episodes: %w", err)
	}
	videos := importer.VideoFiles(files)
	if len(videos) == 0 {
		return importPlan{}, badRelease("no usable video: no video file of at least 20 MiB in download")
	}

	replaceable := map[int64]bool{}
	for _, e := range expected {
		replaceable[e.ID] = r.ReplaceExisting
	}
	var plan importPlan
	add := func(f importer.File, eps []db.Episode) {
		p := episodeImport(r, f, root, series, eps, replaceable)
		if len(p.episodeIDs) == 0 {
			plan.have = true
			return
		}
		plan.files = append(plan.files, p)
	}

	releaseInfo := release.Parse(r.ReleaseTitle)
	trustChoice := isOwn(r) || !releaseInfo.IsTV && len(videos) == 1
	if trustChoice && len(expected) == 1 {
		if f, ok := chosenEpisodeFile(videos, expected[0]); ok {
			add(f, expected)
			return plan, nil
		}
	}
	for _, f := range videos {
		eps, why := episodesInFile(f.Path, episodeInfoForFile(f.Path, releaseInfo, len(videos) == 1), all)
		if why != "" {
			plan.skipped = append(plan.skipped, why)
			continue
		}
		add(f, eps)
	}
	return plan, nil
}

// episodeImport places a file that holds eps, for those of them that have
// no file or may have it replaced.
func episodeImport(r db.Download, f importer.File, root string, series db.Series, eps []db.Episode, replaceable map[int64]bool) fileImport {
	season := int(eps[0].Season)
	numbers := make([]int, len(eps))
	p := fileImport{src: filepath.Join(r.CompleteDir, f.Path), size: f.Size}
	for i, e := range eps {
		numbers[i] = int(e.Episode)
		if e.FilePath != nil && !replaceable[e.ID] {
			continue
		}
		p.episodeIDs = append(p.episodeIDs, e.ID)
		if e.FilePath != nil && !slices.Contains(p.replaces, *e.FilePath) {
			p.replaces = append(p.replaces, *e.FilePath)
		}
	}
	p.dst = filepath.Join(root,
		importer.SeriesFolder(series.Title, int(series.Year)),
		importer.SeasonFolder(season),
		importer.EpisodeFileName(series.Title, season, numbers, eps[0].Title, r.Quality, filepath.Ext(f.Path)))
	return p
}

// episodesInFile looks up the episodes info names; why says what is wrong
// if it names none or one that does not exist.
func episodesInFile(path string, info release.Info, all []db.Episode) (eps []db.Episode, why string) {
	if !info.IsTV || info.SeasonPack || len(info.Episodes) == 0 {
		return nil, fmt.Sprintf("%s: no episode number in name", path)
	}
	for _, n := range info.Episodes {
		i := slices.IndexFunc(all, func(e db.Episode) bool { return int(e.Season) == info.Season && int(e.Episode) == n })
		if i < 0 {
			return nil, fmt.Sprintf("%s: S%02dE%02d is not a known episode", path, info.Season, n)
		}
		eps = append(eps, all[i])
	}
	return eps, ""
}

// chosenEpisodeFile picks the file holding the episode the user chose for
// their own release: the only video, else the largest one named as that
// episode, else the largest one that names no episode at all.
func chosenEpisodeFile(videos []importer.File, chosen db.Episode) (importer.File, bool) {
	if len(videos) == 1 {
		return videos[0], true
	}
	var named, unnamed importer.File
	for _, f := range videos {
		info := episodeInfoForFile(f.Path, release.Info{}, false)
		switch {
		case info.Covers(int(chosen.Season), int(chosen.Episode)):
			if f.Size > named.Size {
				named = f
			}
		case !info.IsTV && f.Size > unnamed.Size:
			unnamed = f
		}
	}
	if named.Path != "" {
		return named, true
	}
	return unnamed, unnamed.Path != ""
}

// episodeInfoForFile finds season/episode numbers for a file: from its
// name, then its folders, then (for a single-file download) the release.
func episodeInfoForFile(path string, releaseInfo release.Info, onlyFile bool) release.Info {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		info := release.Parse(parts[i])
		if info.IsTV && !info.SeasonPack && len(info.Episodes) > 0 {
			return info
		}
	}
	if onlyFile {
		return releaseInfo
	}
	return release.Info{}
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

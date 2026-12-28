package diskimport

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"generic-arr-project/internal/library/settings"
	"generic-arr-project/internal/release"
	"generic-arr-project/internal/store/db"
)

// maxLookupFailures is how many TMDB lookups in a row may fail before a
// scan gives up: TMDB is down or rejects the key.
const maxLookupFailures = 3

// scan finds the titles in roots that the library does not have.
func (s *Service) scan(ctx context.Context, roots []settings.RootFolder) {
	if err := s.scanRoots(ctx, roots); err != nil {
		s.log.Warn().Err(err).Msg("scan for existing files")
		s.update(func(st *Status) {
			*st = Status{State: StateIdle, RootFolderID: st.RootFolderID, Problems: st.Problems, Error: err.Error()}
		})
		return
	}
	s.update(func(st *Status) {
		st.State = StateReady
		s.log.Info().Int("new", len(st.Items)).Int("already", st.AlreadyInLibrary).Msg("scanned for existing files")
	})
}

func (s *Service) scanRoots(ctx context.Context, roots []settings.RootFolder) error {
	have, err := s.libraryFiles(ctx)
	if err != nil {
		return err
	}
	downloads, err := s.settings.DownloadSettings(ctx)
	if err != nil {
		return err
	}
	skip := []string{downloads.IncompleteDir, downloads.CompleteDir}
	var all []found
	for _, r := range roots {
		files := listFiles(r.Path, skip, func(path string, err error) { s.addProblem(path, "Can't be read: %v", err) })
		if r.MediaType == settings.MediaMovie {
			all = append(all, groupMovies(r, files)...)
			continue
		}
		shows, unknown := groupShows(r, files)
		all = append(all, shows...)
		for _, path := range unknown {
			if !have.paths[path] {
				s.addProblem(path, "No season and episode number in the name.")
			}
		}
	}
	slices.SortStableFunc(all, func(a, b found) int { return strings.Compare(strings.ToLower(a.path), strings.ToLower(b.path)) })
	s.update(func(st *Status) { st.Total, s.found = len(all), map[int]found{} })

	failures := 0
	movies := map[int64]bool{} // TMDB ids matched so far
	for i, f := range all {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fresh := have.withoutRecorded(f)
		if len(fresh.files) == 0 {
			s.update(func(st *Status) { st.Done, st.AlreadyInLibrary = i+1, st.AlreadyInLibrary+1 })
			continue
		}
		m, doubt, err := s.match(ctx, fresh)
		if err != nil {
			if failures++; failures >= maxLookupFailures {
				return fmt.Errorf("look up titles: %w", err)
			}
			doubt = fmt.Sprintf("Looking it up failed: %v", err)
		} else {
			failures = 0
		}
		if m != nil && doubt == "" {
			if fresh = have.withoutHeld(fresh, m); len(fresh.files) == 0 {
				s.update(func(st *Status) { st.Done, st.AlreadyInLibrary = i+1, st.AlreadyInLibrary+1 })
				continue
			}
			if f.mediaType == settings.MediaMovie {
				if movies[m.TMDBID] {
					doubt = "Another file is this movie too. The library keeps one."
				}
				movies[m.TMDBID] = true
			}
		}
		s.update(func(st *Status) {
			st.Done = i + 1
			st.Items = append(st.Items, itemOf(i+1, fresh, m, doubt))
			s.found[i+1] = fresh
		})
	}
	return nil
}

func itemOf(id int, f found, m *Match, doubt string) Item {
	item := Item{ID: id, MediaType: f.mediaType, Path: f.path, Size: f.size(), Match: m, Doubt: doubt}
	if f.mediaType == settings.MediaMovie {
		item.Quality = qualityOf(f.files[0].path)
	} else {
		item.Episodes = f.episodeCount()
	}
	return item
}

// qualityOf reads a file's quality from its name; empty if it names none.
func qualityOf(path string) string {
	info := parseName(stem(path))
	if info.Resolution == 0 && info.Source == release.SourceUnknown {
		return ""
	}
	return info.Quality()
}

// libraryFiles is which files and titles the library has.
type libraryFiles struct {
	paths    map[string]bool
	movies   map[int64]bool              // library movies with a file
	episodes map[int64]map[[2]int64]bool // by series: {season, episode} with a file
}

func (s *Service) libraryFiles(ctx context.Context) (libraryFiles, error) {
	have := libraryFiles{paths: map[string]bool{}, movies: map[int64]bool{}, episodes: map[int64]map[[2]int64]bool{}}
	movies, err := s.store.ListMovies(ctx)
	if err != nil {
		return have, fmt.Errorf("list movies: %w", err)
	}
	for _, m := range movies {
		if m.FilePath != nil {
			have.paths[*m.FilePath], have.movies[m.ID] = true, true
		}
	}
	episodes, err := s.store.ListEpisodesWithFile(ctx)
	if err != nil {
		return have, fmt.Errorf("list episodes: %w", err)
	}
	for _, e := range episodes {
		have.paths[*e.FilePath] = true
		if have.episodes[e.SeriesID] == nil {
			have.episodes[e.SeriesID] = map[[2]int64]bool{}
		}
		have.episodes[e.SeriesID][episodeKey(e)] = true
	}
	return have, nil
}

func episodeKey(e db.Episode) [2]int64 { return [2]int64{e.Season, e.Episode} }

// withoutRecorded leaves out the files the library already has on record.
func (l libraryFiles) withoutRecorded(f found) found {
	return f.keep(func(v videoFile) bool { return !l.paths[v.path] })
}

// withoutHeld leaves out the files of a movie or of episodes that m has
// another file for.
func (l libraryFiles) withoutHeld(f found, m *Match) found {
	if m.LibraryID == nil {
		return f
	}
	if f.mediaType == settings.MediaMovie {
		return f.keep(func(videoFile) bool { return !l.movies[*m.LibraryID] })
	}
	held := l.episodes[*m.LibraryID]
	return f.keep(func(v videoFile) bool {
		return slices.ContainsFunc(v.episodes, func(e int) bool { return !held[[2]int64{int64(v.season), int64(e)}] })
	})
}

// keep returns f with only the files that want accepts.
func (f found) keep(want func(videoFile) bool) found {
	var files []videoFile
	for _, v := range f.files {
		if want(v) {
			files = append(files, v)
		}
	}
	f.files = files
	return f
}

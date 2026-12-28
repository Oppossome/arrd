package diskimport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/settings"
	"generic-arr-project/internal/store/db"
)

// chosenItem is a title on disk and what the user says it is.
type chosenItem struct {
	found
	tmdbID int64
}

// importAll adds every chosen item, noting those that fail, then searches
// for the missing episodes of new shows if asked to.
func (s *Service) importAll(ctx context.Context, items []chosenItem, getMissing bool) {
	var search []int64
	for i, item := range items {
		if ctx.Err() != nil {
			return
		}
		var err error
		if item.mediaType == settings.MediaMovie {
			err = s.importMovie(ctx, item)
		} else {
			var added *int64
			if added, err = s.importShow(ctx, item, getMissing); added != nil && getMissing {
				search = append(search, *added)
			}
		}
		if err != nil {
			s.log.Warn().Str("path", item.path).Err(err).Msg("import existing files")
			s.addProblem(item.path, "%v", err)
		}
		s.update(func(st *Status) {
			st.Done = i + 1
			if err == nil {
				st.Imported++
			}
		})
	}
	s.update(func(st *Status) {
		st.State = StateDone
		s.log.Info().Int("imported", st.Imported).Int("problems", len(st.Problems)).Msg("imported existing files")
	})
	for _, id := range search {
		if err := s.searcher.SearchNewSeries(ctx, id); err != nil && ctx.Err() == nil {
			s.log.Warn().Int64("series", id).Err(err).Msg("search after import")
		}
	}
}

// importMovie records item's file, adding the movie if it is not listed.
func (s *Service) importMovie(ctx context.Context, item chosenItem) error {
	file := item.files[0]
	size, err := currentSize(file)
	if err != nil {
		return err
	}
	row, err := s.store.GetMovieByTMDBID(ctx, item.tmdbID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		m, err := s.media.AddMovie(ctx, media.AddMovieInput{TMDBID: item.tmdbID, RootFolderID: &item.rootID})
		if err != nil {
			return err
		}
		row.ID = m.ID
	case err != nil:
		return fmt.Errorf("check library: %w", err)
	case row.FilePath != nil:
		return fmt.Errorf("%s already has a file: %s", row.Title, *row.FilePath)
	}
	quality := media.OptString(qualityOf(file.path))
	if err := s.store.SetMovieFile(ctx, db.SetMovieFileParams{ID: row.ID, FilePath: &file.path, FileQuality: quality, FileSize: &size}); err != nil {
		return fmt.Errorf("record file: %w", err)
	}
	return nil
}

// importShow records item's files for the episodes that have none, adding
// the show if it is not listed; added is its id if it was not.
func (s *Service) importShow(ctx context.Context, item chosenItem, getMissing bool) (added *int64, err error) {
	row, err := s.store.GetSeriesByTMDBID(ctx, item.tmdbID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		monitor := media.MonitorFuture
		if getMissing {
			monitor = media.MonitorAll
		}
		m, err := s.media.AddSeries(ctx, media.AddSeriesInput{TMDBID: item.tmdbID, RootFolderID: &item.rootID, Monitor: monitor})
		if err != nil {
			return nil, err
		}
		row.ID, added = m.ID, &m.ID
	case err != nil:
		return nil, fmt.Errorf("check library: %w", err)
	}
	episodes, err := s.store.ListEpisodes(ctx, row.ID)
	if err != nil {
		return added, fmt.Errorf("list episodes: %w", err)
	}
	files, unmatched := episodeFiles(item.files, episodes)
	if len(files) == 0 {
		return added, errors.New("none of its files is an episode that TMDB lists and that still needs a file")
	}
	err = s.store.WithTx(ctx, func(q *db.Queries) error {
		for _, f := range files {
			if err := q.SetEpisodeFile(ctx, f); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return added, fmt.Errorf("record files: %w", err)
	}
	for _, path := range unmatched {
		s.addProblem(path, "Left out: it's gone, or not an episode TMDB lists that still needs a file.")
	}
	return added, nil
}

// episodeFiles pairs files with the episodes they hold that have none.
// unmatched lists the files that hold no such episode or are gone.
func episodeFiles(files []videoFile, episodes []db.Episode) (out []db.SetEpisodeFileParams, unmatched []string) {
	open := map[[2]int64]int64{}
	for _, e := range episodes {
		if e.FilePath == nil {
			open[episodeKey(e)] = e.ID
		}
	}
	for _, f := range files {
		size, err := currentSize(f)
		quality, matched := media.OptString(qualityOf(f.path)), false
		for _, n := range f.episodes {
			key := [2]int64{int64(f.season), int64(n)}
			id, ok := open[key]
			if !ok || err != nil {
				continue
			}
			delete(open, key) // the first file wins
			matched = true
			out = append(out, db.SetEpisodeFileParams{ID: id, FilePath: &f.path, FileQuality: quality, FileSize: &size})
		}
		if !matched {
			unmatched = append(unmatched, f.path)
		}
	}
	return out, unmatched
}

// currentSize is the size of a file now, which may have changed or gone
// since the scan.
func currentSize(f videoFile) (int64, error) {
	info, err := os.Stat(f.path)
	if err != nil {
		return 0, fmt.Errorf("the file is no longer there: %w", err)
	}
	return info.Size(), nil
}

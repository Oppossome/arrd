package media

import (
	"context"
	"fmt"
	"os"
	"time"

	"generic-arr-project/internal/store/db"
)

// movieFactsAge is how long a movie's rating and dates are kept before they
// are read from TMDB again.
const movieFactsAge = 7 * 24 * time.Hour

// RefreshMovies re-reads the ratings and release dates of movies not read
// for a week, and of those still to come out. Failures are logged and do
// not stop the run.
func (s *Service) RefreshMovies(ctx context.Context) error {
	rows, err := s.store.ListMoviesToRefresh(ctx, db.ListMoviesToRefreshParams{
		Before: s.now().UTC().Add(-movieFactsAge).Format(time.RFC3339), Today: s.Today(),
	})
	if err != nil {
		return fmt.Errorf("list movies to refresh: %w", err)
	}
	for _, r := range rows {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.refreshMovie(ctx, r); err != nil {
			s.log.Warn().Int64("movie", r.ID).Str("title", r.Title).Err(err).Msg("refresh movie")
		}
	}
	return nil
}

func (s *Service) refreshMovie(ctx context.Context, r db.Movie) error {
	meta, err := s.TMDBMovie(ctx, r.TMDBID)
	if err != nil {
		return err
	}
	return s.store.UpdateMovieFacts(ctx, db.UpdateMovieFactsParams{
		ID: r.ID, Rating: &meta.VoteAverage, AvailableFrom: OptString(meta.AvailableFrom),
	})
}

// RecordFileSizes fills in the sizes of files imported before sizes were
// kept. A file that cannot be read is logged and tried again next time.
func (s *Service) RecordFileSizes(ctx context.Context) error {
	movies, err := s.store.ListMoviesMissingFileSize(ctx)
	if err != nil {
		return fmt.Errorf("list movies without a file size: %w", err)
	}
	episodes, err := s.store.ListEpisodesMissingFileSize(ctx)
	if err != nil {
		return fmt.Errorf("list episodes without a file size: %w", err)
	}
	for _, m := range movies {
		if size, ok := s.fileSize(*m.FilePath); ok {
			if err := s.store.SetMovieFileSize(ctx, db.SetMovieFileSizeParams{ID: m.ID, FileSize: &size}); err != nil {
				return fmt.Errorf("save file size: %w", err)
			}
		}
	}
	for _, e := range episodes {
		if size, ok := s.fileSize(*e.FilePath); ok {
			if err := s.store.SetEpisodeFileSize(ctx, db.SetEpisodeFileSizeParams{ID: e.ID, FileSize: &size}); err != nil {
				return fmt.Errorf("save file size: %w", err)
			}
		}
	}
	return nil
}

func (s *Service) fileSize(path string) (int64, bool) {
	info, err := os.Stat(path)
	if err != nil {
		s.log.Warn().Str("file", path).Err(err).Msg("read file size")
		return 0, false
	}
	return info.Size(), true
}

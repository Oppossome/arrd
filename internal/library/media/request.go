package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/store/db"
)

// Requesting a title means asking for it to be downloaded, whether or not it
// is in the library yet.

// ErrNothingToRequest means every requested season is already monitored or
// downloaded, or does not exist.
var ErrNothingToRequest = errors.New("no seasons available to request")

// RequestMovie monitors a TMDB movie and searches for it, adding it to
// rootFolderID (nil: the default movie root folder) if it is not in the
// library. A movie that is already monitored or downloaded is a conflict.
func (s *Service) RequestMovie(ctx context.Context, tmdbID int64, rootFolderID *int64) (Movie, error) {
	row, err := s.store.GetMovieByTMDBID(ctx, tmdbID)
	if errors.Is(err, sql.ErrNoRows) {
		return s.AddMovie(ctx, AddMovieInput{TMDBID: tmdbID, RootFolderID: rootFolderID, Search: true})
	}
	if err != nil {
		return Movie{}, fmt.Errorf("check library: %w", err)
	}
	if row.Monitored || row.FilePath != nil {
		return Movie{}, apperr.Conflict("%s has already been requested", row.Title)
	}
	monitored := true
	m, err := s.UpdateMovie(ctx, row.ID, UpdateMovieInput{Monitored: &monitored, RootFolderID: rootFolderID})
	if err != nil {
		return Movie{}, err
	}
	s.searchIfMissing(ctx, m)
	return m, nil
}

// RetryMovie searches again for a movie, if it is out and still missing.
func (s *Service) RetryMovie(ctx context.Context, id int64) error {
	m, err := s.Movie(ctx, id)
	if err != nil {
		return err
	}
	s.searchIfMissing(ctx, m)
	return nil
}

func (s *Service) searchIfMissing(ctx context.Context, m Movie) {
	if m.Status == MovieMissing {
		s.searchMovieInBackground(ctx, m.ID)
	}
}

// RetrySeries searches again for the episodes a series still wants.
func (s *Service) RetrySeries(ctx context.Context, id int64) {
	s.searchSeriesInBackground(ctx, id)
}

// RequestSeriesInput asks for seasons of a TMDB series.
type RequestSeriesInput struct {
	TMDBID int64
	// RootFolderID is where a series new to the library goes; nil means the
	// default TV root folder.
	RootFolderID *int64
	// Seasons are the season numbers to request; ignored if AllSeasons.
	Seasons []int
	// AllSeasons requests every season except specials.
	AllSeasons bool
}

// Wants reports whether in asks for a season.
func (in RequestSeriesInput) Wants(season int) bool {
	if in.AllSeasons {
		return season != 0
	}
	return slices.Contains(in.Seasons, season)
}

// RequestSeries monitors seasons of a series and searches for them, adding
// the series if it is not in the library. Seasons that are already monitored
// or complete are skipped; if none are left it returns ErrNothingToRequest.
func (s *Service) RequestSeries(ctx context.Context, in RequestSeriesInput) (Series, error) {
	if !in.AllSeasons && len(in.Seasons) == 0 {
		return Series{}, apperr.Invalid("seasons", "is required")
	}
	if err := s.checkSeriesHasSeasons(ctx, in); err != nil {
		return Series{}, err
	}
	id, err := s.EnsureSeriesIn(ctx, in.TMDBID, in.RootFolderID)
	if err != nil {
		return Series{}, err
	}
	err = s.store.WithTx(ctx, func(q *db.Queries) error {
		row, err := q.GetSeries(ctx, id)
		if err != nil {
			return apperr.NotFound(err, "series", id)
		}
		eps, err := q.ListEpisodes(ctx, id)
		if err != nil {
			return fmt.Errorf("list episodes: %w", err)
		}
		return monitorRequested(ctx, q, s.seriesFromRow(row, eps), in)
	})
	if err != nil {
		return Series{}, err
	}
	s.searchSeriesInBackground(ctx, id)
	return s.SeriesDetail(ctx, id)
}

// checkSeriesHasSeasons refuses a request for a series outside the library
// that has none of the wanted seasons, before the series is added for it.
func (s *Service) checkSeriesHasSeasons(ctx context.Context, in RequestSeriesInput) error {
	_, err := s.store.GetSeriesByTMDBID(ctx, in.TMDBID)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check library: %w", err)
	}
	meta, err := s.TMDBSeries(ctx, in.TMDBID)
	if err != nil {
		return err
	}
	for _, season := range meta.Seasons {
		if in.Wants(season.Number) {
			return nil
		}
	}
	return ErrNothingToRequest
}

// monitorRequested monitors the seasons of sr that in still has to add. If
// the series was unmonitored, monitoring left over on its other seasons is
// cleared, so that they don't come along unrequested.
func monitorRequested(ctx context.Context, q *db.Queries, sr Series, in RequestSeriesInput) error {
	monitor := map[int]bool{}
	found := false
	for _, st := range sr.Seasons {
		switch {
		case in.Wants(st.Number) && !sr.Requested(st) && !st.AllDownloaded():
			monitor[st.Number], found = true, true
		case !sr.Monitored && st.Monitored > 0:
			monitor[st.Number] = false
		}
	}
	if !found {
		return ErrNothingToRequest
	}
	for season, monitored := range monitor {
		if _, err := q.SetSeasonMonitored(ctx, db.SetSeasonMonitoredParams{
			SeriesID: sr.ID, Season: int64(season), Monitored: monitored,
		}); err != nil {
			return fmt.Errorf("update season %d: %w", season, err)
		}
	}
	if _, err := q.UpdateSeriesSettings(ctx, db.UpdateSeriesSettingsParams{
		ID: sr.ID, Monitored: true, RootFolderID: sr.RootFolderID,
	}); err != nil {
		return fmt.Errorf("update series: %w", err)
	}
	return nil
}

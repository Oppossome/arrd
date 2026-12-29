package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/settings"
	"generic-arr-project/internal/metadata"
	"generic-arr-project/internal/store/db"
)

// MovieStatus summarises where a movie is in its lifecycle.
type MovieStatus string

const (
	MovieMissing     MovieStatus = "missing"     // monitored, no file, nothing downloading
	MovieDownloading MovieStatus = "downloading" // a download is in progress or awaiting import
	MovieDownloaded  MovieStatus = "downloaded"
	MovieUnmonitored MovieStatus = "unmonitored"
	MovieUpcoming    MovieStatus = "upcoming" // monitored, not out yet
)

// Movie is a movie in the library.
type Movie struct {
	ID            int64   `json:"id"`
	TMDBID        int64   `json:"tmdb_id"`
	IMDBID        *string `json:"imdb_id,omitempty"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	Year          int     `json:"year"`
	Overview      string  `json:"overview"`
	PosterPath    *string `json:"poster_path,omitempty"`
	BackdropPath  *string `json:"backdrop_path,omitempty"`
	RootFolderID  int64   `json:"root_folder_id"`
	Monitored     bool    `json:"monitored"`
	FilePath      *string `json:"file_path,omitempty"`
	FileQuality   *string `json:"file_quality,omitempty"`
	FileSize      *int64  `json:"file_size,omitempty"` // bytes
	// Rating is TMDB's average score, 0-10; nil if unknown.
	Rating *float64 `json:"rating,omitempty"`
	// AvailableFrom is the day (YYYY-MM-DD) it can be watched at home.
	AvailableFrom *string     `json:"available_from,omitempty"`
	AddedAt       string      `json:"added_at"`
	Status        MovieStatus `json:"status"`
}

func movieFromRow(r db.Movie, activeDownload bool, today string) Movie {
	m := Movie{
		ID: r.ID, TMDBID: r.TMDBID, IMDBID: r.IMDBID, Title: r.Title, OriginalTitle: r.OriginalTitle,
		Year: int(r.Year), Overview: r.Overview, PosterPath: r.PosterPath, BackdropPath: OptString(r.BackdropPath), RootFolderID: r.RootFolderID, Monitored: r.Monitored,
		FilePath: r.FilePath, FileQuality: r.FileQuality, FileSize: r.FileSize, AddedAt: r.AddedAt,
		Rating: optRating(r.Rating), AvailableFrom: r.AvailableFrom,
	}
	switch {
	case r.FilePath != nil:
		m.Status = MovieDownloaded
	case activeDownload:
		m.Status = MovieDownloading
	case !r.Monitored:
		m.Status = MovieUnmonitored
	case !MovieIsOut(r, today):
		m.Status = MovieUpcoming
	default:
		m.Status = MovieMissing
	}
	return m
}

// MovieIsOut reports whether m can be watched at home by today
// (YYYY-MM-DD). A movie without a known date counts as out.
func MovieIsOut(m db.Movie, today string) bool {
	return m.AvailableFrom == nil || *m.AvailableFrom <= today
}

// optRating returns nil for a score that is unknown or has no votes.
func optRating(r *float64) *float64 {
	if r == nil || *r == 0 {
		return nil
	}
	return r
}

// LookupMovies searches TMDB, keeping the movies that pass filter and marking
// those in the library. TMDB search takes no genre or language, so the filter
// is applied to its results.
func (s *Service) LookupMovies(ctx context.Context, query string, year int, filter TitleFilter) ([]DiscoverMovie, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, apperr.Invalid("q", "is required")
	}
	tm, err := s.tmdb.Client(ctx)
	if err != nil {
		return nil, err
	}
	movies, err := tm.SearchMovies(ctx, query, year)
	if err != nil {
		return nil, err
	}
	movies = slices.DeleteFunc(movies, func(m metadata.Movie) bool { return !filter.Matches(m.GenreIDs, m.OriginalLanguage) })
	return s.annotateMovies(ctx, movies)
}

// AddMovieInput adds a movie by TMDB ID.
type AddMovieInput struct {
	TMDBID int64 `json:"tmdb_id"`
	// RootFolderID defaults to the default movie root folder.
	RootFolderID *int64 `json:"root_folder_id"`
	// Monitored defaults to true.
	Monitored *bool `json:"monitored"`
	// Search starts an automatic search right after adding, if it is out.
	Search bool `json:"search"`
}

// AddMovie fetches the movie from TMDB and adds it to the library.
func (s *Service) AddMovie(ctx context.Context, in AddMovieInput) (Movie, error) {
	if in.TMDBID <= 0 {
		return Movie{}, apperr.Invalid("tmdb_id", "is required")
	}
	if _, err := s.store.GetMovieByTMDBID(ctx, in.TMDBID); err == nil {
		return Movie{}, apperr.Conflict("movie with TMDB id %d is already in the library", in.TMDBID)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return Movie{}, fmt.Errorf("check existing movie: %w", err)
	}
	root, err := s.settings.RootFolderFor(ctx, settings.MediaMovie, in.RootFolderID)
	if err != nil {
		return Movie{}, err
	}
	tm, err := s.tmdb.Client(ctx)
	if err != nil {
		return Movie{}, err
	}
	meta, err := tm.GetMovie(ctx, in.TMDBID)
	if err != nil {
		if errors.Is(err, metadata.ErrNotFound) {
			return Movie{}, apperr.Invalid("tmdb_id", "no movie with TMDB id %d", in.TMDBID)
		}
		return Movie{}, err
	}
	monitored := in.Monitored == nil || *in.Monitored
	var imdb *string
	if meta.IMDBID != "" {
		imdb = &meta.IMDBID
	}
	row, err := s.store.CreateMovie(ctx, db.CreateMovieParams{
		TMDBID: meta.TMDBID, IMDBID: imdb, Title: meta.Title, OriginalTitle: meta.OriginalTitle,
		Year: int64(meta.Year), Overview: meta.Overview, PosterPath: OptString(meta.PosterPath), BackdropPath: meta.BackdropPath, RootFolderID: root.ID, Monitored: monitored,
		Rating: &meta.VoteAverage, AvailableFrom: OptString(meta.AvailableFrom),
	})
	if err != nil {
		if apperr.IsUniqueViolation(err) {
			return Movie{}, apperr.Conflict("movie with TMDB id %d is already in the library", in.TMDBID)
		}
		return Movie{}, fmt.Errorf("add movie: %w", err)
	}
	s.log.Info().Int64("movie", row.ID).Str("title", row.Title).Int64("year", row.Year).Msg("movie added")
	if in.Search && monitored && MovieIsOut(row, s.Today()) {
		s.searchMovieInBackground(ctx, row.ID)
	}
	return movieFromRow(row, false, s.Today()), nil
}

// searchMovieInBackground searches for a movie without keeping the caller
// waiting. The outcome is visible in the queue and logs.
func (s *Service) searchMovieInBackground(ctx context.Context, id int64) {
	go func() {
		if err := s.searcher.SearchNewMovie(context.WithoutCancel(ctx), id); err != nil {
			s.log.Warn().Int64("movie", id).Err(err).Msg("background search")
		}
	}()
}

// Movies lists the library.
func (s *Service) Movies(ctx context.Context) ([]Movie, error) {
	rows, err := s.store.ListMovies(ctx)
	if err != nil {
		return nil, fmt.Errorf("list movies: %w", err)
	}
	active, err := s.ActiveItems(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Movie, len(rows))
	today := s.Today()
	for i, r := range rows {
		out[i] = movieFromRow(r, active.Movies[r.ID], today)
	}
	return out, nil
}

// Movie returns one movie.
func (s *Service) Movie(ctx context.Context, id int64) (Movie, error) {
	row, err := s.store.GetMovie(ctx, id)
	if err != nil {
		return Movie{}, apperr.NotFound(err, "movie", id)
	}
	dls, err := s.store.ListDownloadsForMovie(ctx, &id)
	if err != nil {
		return Movie{}, fmt.Errorf("list downloads: %w", err)
	}
	return movieFromRow(row, hasActive(dls), s.Today()), nil
}

func hasActive(dls []db.Download) bool {
	for _, d := range dls {
		if d.Status == DownloadDownloading || d.Status == DownloadCompleted {
			return true
		}
	}
	return false
}

// UpdateMovieInput changes a movie's settings; nil fields are unchanged.
type UpdateMovieInput struct {
	Monitored    *bool  `json:"monitored"`
	RootFolderID *int64 `json:"root_folder_id"`
}

// UpdateMovie applies in. Changing the root folder affects future imports
// only; existing files are not moved.
func (s *Service) UpdateMovie(ctx context.Context, id int64, in UpdateMovieInput) (Movie, error) {
	row, err := s.store.GetMovie(ctx, id)
	if err != nil {
		return Movie{}, apperr.NotFound(err, "movie", id)
	}
	params := db.UpdateMovieSettingsParams{ID: id, Monitored: row.Monitored, RootFolderID: row.RootFolderID}
	if in.Monitored != nil {
		params.Monitored = *in.Monitored
	}
	if in.RootFolderID != nil {
		root, err := s.settings.RootFolderFor(ctx, settings.MediaMovie, in.RootFolderID)
		if err != nil {
			return Movie{}, err
		}
		params.RootFolderID = root.ID
	}
	if _, err := s.store.UpdateMovieSettings(ctx, params); err != nil {
		return Movie{}, fmt.Errorf("update movie: %w", err)
	}
	return s.Movie(ctx, id)
}

// DeleteMovie removes a movie from the library. Files on disk and downloads
// in progress are left alone.
func (s *Service) DeleteMovie(ctx context.Context, id int64) error {
	n, err := s.store.DeleteMovie(ctx, id)
	if err != nil {
		return fmt.Errorf("delete movie: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("movie %d: %w", id, apperr.ErrNotFound)
	}
	return nil
}

// OptString returns nil for "", else a pointer to s.
func OptString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

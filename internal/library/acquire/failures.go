package acquire

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/store/db"
	"generic-arr-project/internal/torrent"
)

// maxFailures is how many releases may fail for a movie or episode before
// arrd stops picking releases for it and leaves the choice to the user.
const maxFailures = 3

// badReleaseError means the release itself is no good: trying it again
// would fail the same way.
type badReleaseError struct{ reason string }

func (e *badReleaseError) Error() string { return e.reason }

func badRelease(format string, args ...any) error {
	return &badReleaseError{reason: fmt.Sprintf(format, args...)}
}

// failureHistory is what is remembered about releases that failed.
type failureHistory struct {
	byHash map[string]string    // info hash -> reason
	byName map[namedFail]string // for search results that carry no info hash
	items  map[downloadItem]itemFailures
}

type namedFail struct {
	indexerID int64
	title     string
}

type itemFailures struct {
	count   int
	lastOwn bool // the latest failure was the user's own release
}

func newFailureHistory(rows []db.FailedRelease) failureHistory {
	h := failureHistory{byHash: map[string]string{}, byName: map[namedFail]string{}, items: map[downloadItem]itemFailures{}}
	for _, r := range rows {
		h.byHash[r.InfoHash] = r.Reason
		if r.IndexerID != nil {
			h.byName[namedFail{*r.IndexerID, r.ReleaseTitle}] = r.Reason
		}
		it := downloadItem{movie: r.MovieID != nil, id: deref(r.MovieID) + deref(r.EpisodeID)} // exactly one is set
		h.items[it] = itemFailures{count: h.items[it].count + 1, lastOwn: r.Own}
	}
	return h
}

func (s *Service) failureHistory(ctx context.Context) (failureHistory, error) {
	rows, err := s.store.ListFailedReleases(ctx)
	if err != nil {
		return failureHistory{}, fmt.Errorf("list failed releases: %w", err)
	}
	return newFailureHistory(rows), nil
}

// reason says why a search result failed before, if it did.
func (h failureHistory) reason(infoHash, title string, indexerID int64) (string, bool) {
	if infoHash != "" {
		why, failed := h.byHash[strings.ToLower(infoHash)]
		return why, failed
	}
	why, failed := h.byName[namedFail{indexerID, title}]
	return why, failed
}

// leftToUser reports whether arrd no longer picks releases for it: too many
// failed, or the user's own release did.
func (h failureHistory) leftToUser(it downloadItem) bool {
	f := h.items[it]
	return f.lastOwn || f.count >= maxFailures
}

// failRelease gives up on a download because its release is bad: it is
// stopped, marked failed and remembered, and another release is looked for
// once the current pass over the downloads is done.
func (s *Service) failRelease(ctx context.Context, eng *torrent.Engine, r db.Download, cause error) error {
	if err := s.dropTorrent(ctx, eng, r.InfoHash); err != nil {
		return err
	}
	items, err := s.downloadItems(ctx, r.ID)
	if err != nil {
		return err
	}
	var msg string
	err = s.store.WithTx(ctx, func(q *db.Queries) error {
		if err := rememberFailure(ctx, q, r, items, cause); err != nil {
			return err
		}
		rows, err := q.ListFailedReleases(ctx)
		if err != nil {
			return err
		}
		msg = failureMessage(cause, isOwn(r), newFailureHistory(rows), items)
		return q.MarkDownloadFailed(ctx, db.MarkDownloadFailedParams{ID: r.ID, Error: &msg})
	})
	if err != nil {
		return fmt.Errorf("%w (and recording the failure: %w)", cause, err)
	}
	s.log.Warn().Int64("download", r.ID).Str("release", r.ReleaseTitle).Err(cause).Msg("release failed")
	if !isOwn(r) {
		s.addFailed(r)
	}
	return nil
}

func rememberFailure(ctx context.Context, q *db.Queries, r db.Download, items []downloadItem, cause error) error {
	for _, it := range items {
		var movieID, episodeID *int64
		if it.movie {
			movieID = &it.id
		} else {
			episodeID = &it.id
		}
		if err := q.DeleteFailedRelease(ctx, db.DeleteFailedReleaseParams{InfoHash: r.InfoHash, MovieID: movieID, EpisodeID: episodeID}); err != nil {
			return err
		}
		if err := q.AddFailedRelease(ctx, db.AddFailedReleaseParams{
			InfoHash: r.InfoHash, ReleaseTitle: r.ReleaseTitle, IndexerID: r.IndexerID,
			MovieID: movieID, EpisodeID: episodeID, Own: isOwn(r), Reason: cause.Error(),
		}); err != nil {
			return err
		}
	}
	return nil
}

// failureMessage is what the user is told: why the release failed, and
// when it is up to them to pick another.
func failureMessage(cause error, own bool, h failureHistory, items []downloadItem) string {
	if own {
		return cause.Error() + ". You added this release yourself, so arrd won't pick a different one"
	}
	for _, it := range items {
		if h.leftToUser(it) {
			return fmt.Sprintf("%v. %d releases have failed, so arrd has stopped looking; pick one yourself", cause, h.items[it].count)
		}
	}
	return cause.Error()
}

// isOwn reports whether the user added r themselves: it came from no
// indexer. (So does a download whose indexer was deleted since; arrd then
// leaves the next choice to the user.)
func isOwn(r db.Download) bool { return r.IndexerID == nil }

func (s *Service) downloadItems(ctx context.Context, downloadID int64) ([]downloadItem, error) {
	movies, err := s.store.ListDownloadItemMovies(ctx, downloadID)
	if err != nil {
		return nil, fmt.Errorf("list download movies: %w", err)
	}
	episodes, err := s.store.ListDownloadItemEpisodes(ctx, downloadID)
	if err != nil {
		return nil, fmt.Errorf("list download episodes: %w", err)
	}
	out := make([]downloadItem, 0, len(movies)+len(episodes))
	for _, m := range movies {
		out = append(out, downloadItem{movie: true, id: m.ID})
	}
	for _, e := range episodes {
		out = append(out, downloadItem{id: e.ID})
	}
	return out, nil
}

func (s *Service) addFailed(r db.Download) {
	s.importMu.Lock()
	defer s.importMu.Unlock()
	s.failed = append(s.failed, r)
}

// takeFailed returns the downloads that failed since the last call.
func (s *Service) takeFailed() []db.Download {
	s.importMu.Lock()
	defer s.importMu.Unlock()
	out := s.failed
	s.failed = nil
	return out
}

// grabNextBest looks for another release for everything a failed download
// was meant to bring in and that is still missing.
func (s *Service) grabNextBest(ctx context.Context, r db.Download) error {
	movies, err := s.store.ListDownloadItemMovies(ctx, r.ID)
	if err != nil {
		return fmt.Errorf("list download movies: %w", err)
	}
	if len(movies) > 0 {
		return s.nextBestMovies(ctx, r, movies)
	}
	episodes, err := s.store.ListDownloadItemEpisodes(ctx, r.ID)
	if err != nil {
		return fmt.Errorf("list download episodes: %w", err)
	}
	return s.nextBestEpisodes(ctx, episodes)
}

// nextBestMovies tries another pack for a failed pack, then each movie.
func (s *Service) nextBestMovies(ctx context.Context, r db.Download, movies []db.Movie) error {
	var errs []error
	if len(movies) > 1 && r.MovieID != nil {
		missing, err := s.missingMovies(ctx, movies)
		if err != nil {
			return err
		}
		if len(missing) > 1 {
			errs = append(errs, s.nextBestPack(ctx, *r.MovieID))
		}
	}
	missing, err := s.missingMovies(ctx, movies)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, m := range missing {
		if _, err := s.autoSearch(ctx, movieWant{s: s, movie: m}, nil); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", movieLabel(m), err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) nextBestPack(ctx context.Context, anchorID int64) error {
	anchor, err := s.store.GetMovie(ctx, anchorID)
	if err != nil {
		return fmt.Errorf("load movie %d: %w", anchorID, err)
	}
	w, err := s.resolve(ctx, CollectionTarget(anchor.TMDBID))
	if err != nil {
		return err
	}
	_, err = s.autoSearch(ctx, w, nil)
	return err
}

// missingMovies keeps the movies arrd may pick a release for: no file, not
// being downloaded, and not left to the user.
func (s *Service) missingMovies(ctx context.Context, movies []db.Movie) ([]db.Movie, error) {
	active, err := s.media.ActiveItems(ctx)
	if err != nil {
		return nil, err
	}
	history, err := s.failureHistory(ctx)
	if err != nil {
		return nil, err
	}
	var out []db.Movie
	for _, m := range movies {
		if m.FilePath == nil && !active.Movies[m.ID] && !history.leftToUser(downloadItem{movie: true, id: m.ID}) {
			out = append(out, m)
		}
	}
	return out, nil
}

func (s *Service) nextBestEpisodes(ctx context.Context, episodes []db.Episode) error {
	history, err := s.failureHistory(ctx)
	if err != nil {
		return err
	}
	type seasonKey struct{ series, season int64 }
	var seasons []seasonKey
	failed, seen := map[int64]bool{}, map[seasonKey]bool{}
	for _, e := range episodes {
		if history.leftToUser(downloadItem{id: e.ID}) {
			continue
		}
		failed[e.ID] = true
		if k := (seasonKey{e.SeriesID, e.Season}); !seen[k] {
			seen[k] = true
			seasons = append(seasons, k)
		}
	}
	var errs []error
	for _, k := range seasons {
		_, err := s.autoSearchSeason(ctx, k.series, int(k.season), func(e db.Episode) bool { return failed[e.ID] })
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// earlierDownload says which earlier download to forget so the release with
// infoHash can be downloaded again, if the user chose it: one that failed, or
// one that was imported and whose files may have been replaced since. A
// release arrd chose is refused if it failed before.
func (s *Service) earlierDownload(ctx context.Context, infoHash string, by chooser) (*db.Download, error) {
	if by == byArrd {
		history, err := s.failureHistory(ctx)
		if err != nil {
			return nil, err
		}
		if why, failed := history.byHash[infoHash]; failed {
			return nil, fmt.Errorf("this release failed before: %s", why)
		}
		return nil, nil
	}
	row, err := s.store.GetDownloadByInfoHash(ctx, infoHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("check downloads: %w", err)
	}
	if row.Status != media.DownloadFailed && row.Status != media.DownloadImported {
		return nil, apperr.Conflict("This release is already in your downloads.")
	}
	return &row, nil
}

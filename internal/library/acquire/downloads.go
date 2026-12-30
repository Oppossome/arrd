package acquire

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/anacrolix/torrent/metainfo"

	"generic-arr-project/internal/indexer"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/engine"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/settings"
	"generic-arr-project/internal/store/db"
	"generic-arr-project/internal/torrent"
)

const (
	importRetryDelay = 5 * time.Minute
	removeTimeout    = 30 * time.Second
)

// Download is a grabbed torrent with its live progress.
type Download struct {
	ID       int64  `json:"id"`
	MovieID  *int64 `json:"movie_id,omitempty"`
	SeriesID *int64 `json:"series_id,omitempty"`
	// Title, Year and the image paths describe the movie or series;
	// Episodes lists TV episode codes ("S01E02"). Filled by Queue.
	Title        string   `json:"title,omitempty"`
	Year         int      `json:"year,omitempty"`
	PosterPath   *string  `json:"poster_path,omitempty"`
	BackdropPath *string  `json:"backdrop_path,omitempty"`
	Episodes     []string `json:"episodes,omitempty"`
	// Movies lists the movies of a multi-movie pack ("Title (Year)").
	// Filled by Queue.
	Movies       []string          `json:"movies,omitempty"`
	Paused       bool              `json:"paused"`
	IndexerID    *int64            `json:"indexer_id,omitempty"`
	InfoHash     string            `json:"info_hash"`
	ReleaseTitle string            `json:"release_title"`
	Quality      string            `json:"quality"`
	Size         int64             `json:"size"`
	Status       string            `json:"status"`
	Error        *string           `json:"error,omitempty"`
	AddedAt      string            `json:"added_at"`
	CompletedAt  *string           `json:"completed_at,omitempty"`
	ImportedAt   *string           `json:"imported_at,omitempty"`
	Progress     *torrent.Progress `json:"progress,omitempty"` // nil if not in the engine
	// PeerCountries counts connected peers by country, most first; nil if
	// not in the engine.
	PeerCountries []CountryCount `json:"peer_countries,omitempty"`
	Seeding       *Seeding       `json:"seeding,omitempty"` // nil unless imported and still seeding
}

// Seeding is what an imported download has given back, as last saved.
type Seeding struct {
	UploadedBytes int64 `json:"uploaded_bytes"`
	SeededSeconds int64 `json:"seeded_seconds"`
}

// CountryCount is how many peers are in one country. Country is an ISO
// 3166-1 alpha-2 code, or "" when the location is unknown.
type CountryCount struct {
	Country string `json:"country"`
	Count   int    `json:"count"`
}

// Peer is a connected peer of a download, located by IP.
type Peer struct {
	torrent.Peer
	// Country is an ISO 3166-1 alpha-2 code, or "" when unknown.
	Country string
}

func (s *Service) downloadFromRow(eng *torrent.Engine, r db.Download) Download {
	d := Download{
		ID: r.ID, MovieID: r.MovieID, SeriesID: r.SeriesID, IndexerID: r.IndexerID, InfoHash: r.InfoHash, ReleaseTitle: r.ReleaseTitle,
		Quality: r.Quality, Size: r.Size, Status: r.Status, Error: r.Error, AddedAt: r.AddedAt,
		CompletedAt: r.CompletedAt, ImportedAt: r.ImportedAt, Paused: r.Paused,
	}
	if r.Status == media.DownloadCompleted && r.NeedsMatch {
		d.Status = media.DownloadUnmatched
	}
	seeding := &Seeding{UploadedBytes: r.UploadedBytes, SeededSeconds: r.SeededSeconds}
	if eng == nil {
		if willSeed(r) {
			d.Seeding = seeding
		}
		return d
	}
	if dl, ok := eng.Get(r.InfoHash); ok {
		if r.Status == media.DownloadImported && !r.SeedingStopped {
			d.Seeding = seeding
		}
		p := dl.Progress()
		d.Progress = &p
		d.PeerCountries = countPeerCountries(s.locatePeers(dl.Peers()))
	}
	return d
}

// willSeed reports whether a new engine seeds an imported download: no limit
// was reached, and its data is still there (not with import mode "move", or
// once the user cleaned up).
func willSeed(r db.Download) bool {
	return r.Status == media.DownloadImported && !r.SeedingStopped && seedDataPresent(r)
}

// locatePeers adds each peer's country.
func (s *Service) locatePeers(peers []torrent.Peer) []Peer {
	out := make([]Peer, len(peers))
	for i, p := range peers {
		out[i] = Peer{Peer: p, Country: s.geo.Country(p.Addr)}
	}
	return out
}

// countPeerCountries groups peers by country, most first, then by code.
func countPeerCountries(peers []Peer) []CountryCount {
	counts := map[string]int{}
	for _, p := range peers {
		counts[p.Country]++
	}
	out := make([]CountryCount, 0, len(counts))
	for c, n := range counts {
		out = append(out, CountryCount{Country: c, Count: n})
	}
	slices.SortFunc(out, func(a, b CountryCount) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Country, b.Country)
	})
	return out
}

// grabTarget says what a download is for. movieID or seriesID is the
// title it was grabbed for (its name and art in the queue); movieIDs and
// episodeIDs are the items it is expected to contain.
type grabTarget struct {
	movieID    *int64
	seriesID   *int64
	movieIDs   []int64
	episodeIDs []int64
	by         chooser
	replace    bool // importing replaces files the items already have
}

// resolveRelease fetches what a release points at through the indexer's
// signed-in session, on the traffic network.
func (s *Service) resolveRelease(ctx context.Context, ixRow db.Indexer, r indexer.Release) (indexer.TorrentSource, error) {
	if r.MagnetURI != "" {
		return indexer.TorrentSource{Magnet: r.MagnetURI}, nil
	}
	searcher, err := s.indexers.Searcher(ctx, ixRow)
	if err != nil {
		return indexer.TorrentSource{}, err
	}
	return searcher.Resolve(ctx, r)
}

func (s *Service) grab(ctx context.Context, target grabTarget, r ReleaseResult) (Download, error) {
	if strings.TrimSpace(r.Title) == "" {
		return Download{}, apperr.Invalid("title", "is required")
	}
	if r.MagnetURI == "" && r.DownloadURL == "" {
		return Download{}, apperr.Invalid("download_url", "a download_url or magnet_uri is required")
	}
	ixRow, err := s.store.GetIndexer(ctx, r.IndexerID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Download{}, apperr.Invalid("indexer_id", "indexer %d does not exist", r.IndexerID)
		}
		return Download{}, fmt.Errorf("load indexer: %w", err)
	}
	src, err := s.resolveRelease(ctx, ixRow, indexer.Release{
		Title: r.Title, MagnetURI: r.MagnetURI, DownloadURL: r.DownloadURL, InfoHash: r.InfoHash,
	})
	if err != nil {
		return Download{}, fmt.Errorf("fetch release from %s: %w", ixRow.Name, err)
	}
	return s.add(ctx, target, addition{title: r.Title, size: r.Size, source: src, indexerID: &ixRow.ID, from: ixRow.Name})
}

// addition is a release ready to be added to the engine.
type addition struct {
	title     string
	size      int64
	source    indexer.TorrentSource
	indexerID *int64 // nil for the user's own release
	from      string // where it came from, for the log
}

func (a addition) identify() (torrent.Identity, error) {
	if a.source.Magnet != "" {
		return torrent.IdentifyMagnet(a.source.Magnet)
	}
	return torrent.IdentifyTorrent(a.source.MetaInfo)
}

// add starts downloading a for target.
func (s *Service) add(ctx context.Context, target grabTarget, a addition) (Download, error) {
	id, err := a.identify()
	if err != nil {
		return Download{}, err
	}
	dirs, err := s.settings.DownloadSettings(ctx)
	if err != nil {
		return Download{}, err
	}
	earlier, err := s.earlierDownload(ctx, id.InfoHash, target.by)
	if err != nil {
		return Download{}, err
	}
	var out Download
	err = s.engine.WithEngine(func(eng *torrent.Engine) error {
		var err error
		out, err = s.addAndRecord(ctx, eng, target, a, dirs, earlier)
		return err
	})
	return out, err
}

// addAndRecord adds a release to the engine and records it, in place of
// earlier (nil: none), a finished or failed download of the same torrent.
func (s *Service) addAndRecord(ctx context.Context, eng *torrent.Engine, target grabTarget, a addition, dirs settings.DownloadSettings, earlier *db.Download) (Download, error) {
	if earlier != nil {
		if earlier.Status == media.DownloadImported && seedDataPresent(*earlier) {
			// Its files are still there: use them, and download only what is
			// missing from them.
			dirs.IncompleteDir, dirs.CompleteDir = earlier.CompleteDir, earlier.CompleteDir
		}
		if err := s.dropTorrent(ctx, eng, earlier.InfoHash); err != nil {
			return Download{}, err
		}
	}
	var dl *torrent.Download
	var magnet *string
	var err error
	if a.source.Magnet != "" {
		magnet = &a.source.Magnet
		dl, err = eng.AddMagnet(a.source.Magnet, dirs.IncompleteDir)
	} else {
		dl, err = eng.AddTorrentBytes(a.source.MetaInfo, dirs.IncompleteDir)
	}
	if err != nil {
		if strings.Contains(err.Error(), "already in the engine") {
			return Download{}, apperr.Conflict("%v", err)
		}
		return Download{}, err
	}

	var row db.Download
	err = s.store.WithTx(ctx, func(q *db.Queries) error {
		if earlier != nil {
			if _, err := q.DeleteDownload(ctx, earlier.ID); err != nil {
				return err
			}
		}
		var err error
		row, err = q.CreateDownload(ctx, db.CreateDownloadParams{
			MovieID: target.movieID, SeriesID: target.seriesID, IndexerID: a.indexerID, InfoHash: dl.InfoHash(),
			ReleaseTitle: a.title, Quality: releaseQuality(a.title, dl.Files()), Size: a.size, Magnet: magnet, Metainfo: a.source.MetaInfo,
			IncompleteDir: dirs.IncompleteDir, CompleteDir: dirs.CompleteDir, ReplaceExisting: target.replace,
		})
		if err != nil {
			return err
		}
		return addItems(ctx, q, row.ID, target.items())
	})
	if err != nil {
		if rmErr := s.dropTorrent(context.WithoutCancel(ctx), eng, dl.InfoHash()); rmErr != nil {
			s.log.Error().Str("info_hash", dl.InfoHash()).Err(rmErr).Msg("remove torrent after failed grab")
		}
		if apperr.IsUniqueViolation(err) {
			return Download{}, apperr.Conflict("torrent %s was already grabbed", dl.InfoHash())
		}
		return Download{}, fmt.Errorf("record download: %w", err)
	}
	s.log.Info().Str("release", a.title).Str("from", a.from).Str("info_hash", row.InfoHash).
		Int64("movie", deref(target.movieID)).Int64("series", deref(target.seriesID)).Int("episodes", len(target.episodeIDs)).Int("pack_movies", len(target.movieIDs)).
		Msg("grabbed release")
	return s.downloadFromRow(eng, row), nil
}

func addItems(ctx context.Context, q *db.Queries, downloadID int64, items []downloadItem) error {
	for _, it := range items {
		p := db.AddDownloadItemParams{DownloadID: downloadID}
		if it.movie {
			p.MovieID = &it.id
		} else {
			p.EpisodeID = &it.id
		}
		if err := q.AddDownloadItem(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// dropTorrent removes a torrent from the engine, if it is there, keeping
// its data.
func (s *Service) dropTorrent(ctx context.Context, eng *torrent.Engine, infoHash string) error {
	dl, ok := eng.Get(infoHash)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, removeTimeout)
	defer cancel()
	return dl.Remove(ctx)
}

// RemoveDownload stops a download and forgets it. With deleteData, the
// torrent's files in the download directories are deleted too (library
// files are never touched).
func (s *Service) RemoveDownload(ctx context.Context, id int64, deleteData bool) error {
	row, err := s.store.GetDownload(ctx, id)
	if err != nil {
		return apperr.NotFound(err, "download", id)
	}
	// Hold the runtime for the whole removal so the engine is not swapped.
	s.engine.Inspect(func(rt *engine.Runtime, _ error) { err = s.removeDownload(ctx, rt, row, deleteData) })
	return err
}

func (s *Service) removeDownload(ctx context.Context, rt *engine.Runtime, row db.Download, deleteData bool) error {
	name := "" // stays empty without metadata: there is no data either
	if row.Metainfo != nil {
		name, _ = torrentName(row.Metainfo)
	}
	if rt != nil {
		if dl, ok := rt.Engine.Get(row.InfoHash); ok {
			if dl.HaveInfo() {
				name = dl.Name()
			}
			if err := s.dropTorrent(ctx, rt.Engine, row.InfoHash); err != nil {
				return err
			}
		}
	}
	if deleteData && (name != "" || row.Metainfo != nil) {
		if err := deleteTorrentData(name, row.IncompleteDir, row.CompleteDir); err != nil {
			return err
		}
	}
	if _, err := s.store.DeleteDownload(ctx, row.ID); err != nil {
		return fmt.Errorf("delete download: %w", err)
	}
	return nil
}

func deleteTorrentData(name string, dirs ...string) error {
	if name == "" || name != filepath.Base(name) || name == "." || name == ".." {
		return fmt.Errorf("refusing to delete data: unsafe or unknown torrent name %q", name)
	}
	for _, dir := range dirs {
		p := filepath.Join(dir, name)
		for _, candidate := range []string{p, p + ".part"} {
			if err := os.RemoveAll(candidate); err != nil {
				return fmt.Errorf("delete %s: %w", candidate, err)
			}
		}
	}
	return nil
}

func torrentName(metainfoBytes []byte) (string, error) {
	mi, err := metainfo.Load(strings.NewReader(string(metainfoBytes)))
	if err != nil {
		return "", err
	}
	info, err := mi.UnmarshalInfo()
	if err != nil {
		return "", err
	}
	return info.BestName(), nil
}

// RestoreDownloads re-adds every unfinished or seeding download to a new
// engine.
func (s *Service) RestoreDownloads(ctx context.Context, eng *torrent.Engine) error {
	seeding, err := s.settings.SeedingSettings(ctx)
	if err != nil {
		return err
	}
	eng.SetUploadLimit(seeding.UploadLimitBytes())
	rows, err := s.store.ListDownloads(ctx)
	if err != nil {
		return fmt.Errorf("list downloads: %w", err)
	}
	for _, r := range rows {
		if r.Status == media.DownloadFailed {
			continue
		}
		if r.Status == media.DownloadImported && !willSeed(r) {
			continue // re-adding one without its data would download it again
		}
		if err := s.ensureInEngine(ctx, eng, r); err != nil {
			s.log.Error().Int64("download", r.ID).Str("release", r.ReleaseTitle).Err(err).Msg("restore download")
			s.setDownloadError(ctx, r.ID, err)
		}
	}
	return nil
}

// ensureInEngine adds r to the engine if it is not there, in the directory
// that matches its status. A downloading row whose data already sits in
// complete_dir (a crash between moving and recording it) is promoted.
func (s *Service) ensureInEngine(ctx context.Context, eng *torrent.Engine, r db.Download) error {
	if _, ok := eng.Get(r.InfoHash); ok {
		return nil
	}
	dir := r.CompleteDir
	if r.Status == media.DownloadDownloading {
		dir = r.IncompleteDir
		if r.Metainfo != nil && r.IncompleteDir != r.CompleteDir {
			if name, err := torrentName(r.Metainfo); err == nil && !exists(filepath.Join(r.IncompleteDir, name)) && exists(filepath.Join(r.CompleteDir, name)) {
				dir = r.CompleteDir
				if err := s.store.MarkDownloadCompleted(ctx, r.ID); err != nil {
					return fmt.Errorf("mark completed: %w", err)
				}
			}
		}
	}
	var dl *torrent.Download
	var err error
	if r.Metainfo != nil {
		dl, err = eng.AddTorrentBytes(r.Metainfo, dir)
	} else if r.Magnet != nil {
		dl, err = eng.AddMagnet(*r.Magnet, dir)
	} else {
		err = errors.New("download has neither metainfo nor magnet")
	}
	if err != nil {
		return err
	}
	// A row promoted to completed above is no longer pausable.
	if r.Paused && r.Status == media.DownloadDownloading && dir == r.IncompleteDir {
		dl.Pause()
	}
	return nil
}

// seedDataPresent reports whether an imported download's data is still in
// its complete directory.
func seedDataPresent(r db.Download) bool {
	if r.Metainfo == nil {
		return false
	}
	name, err := torrentName(r.Metainfo)
	if err != nil {
		return false
	}
	return exists(filepath.Join(r.CompleteDir, name))
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// ProcessDownloads advances every download one step: saving metadata,
// moving finished data to complete_dir, and importing. Bad releases are
// given up on and the next best is grabbed. It is called periodically by
// the scheduler.
func (s *Service) ProcessDownloads(ctx context.Context) error {
	s.processMu.Lock()
	defer s.processMu.Unlock()
	var err error
	s.engine.Inspect(func(rt *engine.Runtime, _ error) {
		if rt != nil { // else nothing to do; the scheduler retries the runtime
			err = s.processDownloads(ctx, rt.Engine, rt.Online())
		}
	})
	// Grabbing locks the runtime itself, so it waits until here.
	for _, r := range s.takeFailed() {
		if searchErr := s.grabNextBest(ctx, r); searchErr != nil {
			s.log.Warn().Int64("download", r.ID).Str("release", r.ReleaseTitle).Err(searchErr).Msg("find another release")
		}
	}
	return err
}

func (s *Service) processDownloads(ctx context.Context, eng *torrent.Engine, online bool) error {
	downloading, err := s.store.ListDownloadsByStatus(ctx, media.DownloadDownloading)
	if err != nil {
		return fmt.Errorf("list downloads: %w", err)
	}
	s.forgetStalls(downloading)
	for _, r := range downloading {
		if err := s.processDownloading(ctx, eng, r, online); err != nil {
			s.log.Error().Int64("download", r.ID).Str("release", r.ReleaseTitle).Err(err).Msg("process download")
			s.setDownloadError(ctx, r.ID, err)
		}
	}
	completed, err := s.store.ListDownloadsByStatus(ctx, media.DownloadCompleted)
	if err != nil {
		return fmt.Errorf("list downloads: %w", err)
	}
	for _, r := range completed {
		s.maybeImport(ctx, eng, r)
	}
	return s.limitSeeding(ctx, eng, online)
}

func (s *Service) processDownloading(ctx context.Context, eng *torrent.Engine, r db.Download, online bool) error {
	dl, ok := eng.Get(r.InfoHash)
	if !ok {
		s.log.Warn().Int64("download", r.ID).Msg("download missing from engine, re-adding")
		return s.ensureInEngine(ctx, eng, r)
	}
	if dl.HaveInfo() && r.Metainfo == nil {
		var err error
		if r, err = s.saveMetadata(ctx, r, dl); err != nil {
			return err
		}
	}
	if dl.Complete() {
		return s.finishDownload(ctx, eng, r, dl)
	}
	err := s.checkStall(ctx, r, dl, online)
	if bad := (*badReleaseError)(nil); errors.As(err, &bad) {
		return s.failRelease(ctx, eng, r, bad)
	}
	return err
}

// saveMetadata stores the metadata a magnet link lacked. The user's own
// release is renamed to what its torrent is called: until now it had the
// link's name, if any.
func (s *Service) saveMetadata(ctx context.Context, r db.Download, dl *torrent.Download) (db.Download, error) {
	raw, err := dl.MetaInfo()
	if err != nil {
		return r, err
	}
	if err := s.store.SetDownloadMetainfo(ctx, db.SetDownloadMetainfoParams{ID: r.ID, Metainfo: raw}); err != nil {
		return r, fmt.Errorf("save metainfo: %w", err)
	}
	r.Metainfo = raw
	if !isOwn(r) {
		return r, nil
	}
	r.ReleaseTitle, r.Quality, r.Size = dl.Name(), releaseQuality(dl.Name(), dl.Files()), dl.Progress().BytesTotal
	if err := s.store.SetDownloadRelease(ctx, db.SetDownloadReleaseParams{ID: r.ID, ReleaseTitle: r.ReleaseTitle, Quality: r.Quality, Size: r.Size}); err != nil {
		return r, fmt.Errorf("save release name: %w", err)
	}
	return r, nil
}

// finishDownload moves the data from incomplete_dir to complete_dir,
// re-adds the torrent there so it keeps seeding, and records completion.
func (s *Service) finishDownload(ctx context.Context, eng *torrent.Engine, r db.Download, dl *torrent.Download) error {
	if r.IncompleteDir != r.CompleteDir {
		name := dl.Name()
		if name == "" || name != filepath.Base(name) {
			return fmt.Errorf("unsafe torrent name %q", name)
		}
		src, dst := filepath.Join(r.IncompleteDir, name), filepath.Join(r.CompleteDir, name)
		if exists(dst) {
			return s.failDownload(ctx, r.ID, fmt.Errorf("%s already exists in the complete directory", dst))
		}
		rmCtx, cancel := context.WithTimeout(ctx, removeTimeout)
		defer cancel()
		if err := dl.Remove(rmCtx); err != nil {
			return err
		}
		if err := os.Rename(src, dst); err != nil {
			// Put the torrent back where it was so it keeps seeding.
			if _, addErr := eng.AddTorrentBytes(r.Metainfo, r.IncompleteDir); addErr != nil {
				s.log.Error().Int64("download", r.ID).Err(addErr).Msg("re-add after failed move")
			}
			return s.failDownload(ctx, r.ID, fmt.Errorf("move to complete directory (incomplete and complete directories must be on the same filesystem): %w", err))
		}
		if _, err := eng.AddTorrentBytes(r.Metainfo, r.CompleteDir); err != nil {
			return fmt.Errorf("re-add for seeding: %w", err)
		}
	}
	if err := s.store.MarkDownloadCompleted(ctx, r.ID); err != nil {
		return fmt.Errorf("mark completed: %w", err)
	}
	s.log.Info().Int64("download", r.ID).Str("release", r.ReleaseTitle).Msg("download complete")
	r.Status = media.DownloadCompleted
	s.maybeImport(ctx, eng, r)
	return nil
}

func (s *Service) failDownload(ctx context.Context, id int64, cause error) error {
	msg := cause.Error()
	if err := s.store.MarkDownloadFailed(ctx, db.MarkDownloadFailedParams{ID: id, Error: &msg}); err != nil {
		return fmt.Errorf("%w (and recording the failure: %v)", cause, err)
	}
	s.log.Error().Int64("download", id).Err(cause).Msg("download failed")
	return nil
}

func (s *Service) setDownloadError(ctx context.Context, id int64, cause error) {
	msg := cause.Error()
	if err := s.store.SetDownloadError(ctx, db.SetDownloadErrorParams{ID: id, Error: &msg}); err != nil {
		s.log.Error().Int64("download", id).Err(err).Msg("record download error")
	}
}

// maybeImport imports a completed download unless a recent attempt failed.
// Problems that may pass are retried; a bad release is given up on.
func (s *Service) maybeImport(ctx context.Context, eng *torrent.Engine, r db.Download) {
	s.importMu.Lock()
	next, waiting := s.importRetry[r.ID]
	s.importMu.Unlock()
	if waiting && time.Now().Before(next) {
		return
	}
	err := s.importDownload(ctx, eng, r)
	if bad := (*badReleaseError)(nil); errors.As(err, &bad) {
		err = s.failRelease(ctx, eng, r, bad)
	}
	if err != nil {
		s.log.Warn().Int64("download", r.ID).Str("release", r.ReleaseTitle).Dur("retry_in", importRetryDelay).Err(err).Msg("import failed, will retry")
		s.setDownloadError(ctx, r.ID, fmt.Errorf("import: %w", err))
		s.importMu.Lock()
		s.importRetry[r.ID] = time.Now().Add(importRetryDelay)
		s.importMu.Unlock()
		return
	}
	s.importMu.Lock()
	delete(s.importRetry, r.ID)
	s.importMu.Unlock()
}

// QueueFilter narrows Queue to one movie or series; zero means all.
type QueueFilter struct {
	MovieID  *int64
	SeriesID *int64
}

// Queue lists downloads, newest first, with the title of what each is for.
func (s *Service) Queue(ctx context.Context, f QueueFilter) ([]Download, error) {
	var rows []db.Download
	var err error
	switch {
	case f.MovieID != nil && f.SeriesID != nil:
		return nil, apperr.Invalid("movie_id", "filter by movie_id or series_id, not both")
	case f.MovieID != nil:
		rows, err = s.store.ListDownloadsForMovie(ctx, f.MovieID)
	case f.SeriesID != nil:
		rows, err = s.store.ListDownloadsForSeries(ctx, f.SeriesID)
	default:
		rows, err = s.store.ListDownloads(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("list downloads: %w", err)
	}

	type named struct {
		title    string
		year     int
		poster   *string
		backdrop *string
	}
	// One lookup per distinct movie or series, not per row.
	movies, series := map[int64]named{}, map[int64]named{}
	for _, r := range rows {
		if r.MovieID != nil {
			if _, seen := movies[*r.MovieID]; !seen {
				if m, err := s.store.GetMovie(ctx, *r.MovieID); err == nil {
					movies[*r.MovieID] = named{m.Title, int(m.Year), m.PosterPath, media.OptString(m.BackdropPath)}
				} else {
					movies[*r.MovieID] = named{}
				}
			}
		}
		if r.SeriesID != nil {
			if _, seen := series[*r.SeriesID]; !seen {
				if sr, err := s.store.GetSeries(ctx, *r.SeriesID); err == nil {
					series[*r.SeriesID] = named{sr.Title, int(sr.Year), sr.PosterPath, media.OptString(sr.BackdropPath)}
				} else {
					series[*r.SeriesID] = named{}
				}
			}
		}
	}

	eng := s.engine.CurrentEngine()
	out := make([]Download, len(rows))
	for i, r := range rows {
		d := s.downloadFromRow(eng, r)
		switch {
		case r.MovieID != nil:
			n := movies[*r.MovieID]
			d.Title, d.Year, d.PosterPath, d.BackdropPath = n.title, n.year, n.poster, n.backdrop
		case r.SeriesID != nil:
			n := series[*r.SeriesID]
			d.Title, d.Year, d.PosterPath, d.BackdropPath = n.title, n.year, n.poster, n.backdrop
		}
		if err := s.describeItems(ctx, &d); err != nil {
			return nil, err
		}
		out[i] = d
	}
	return out, nil
}

// ActiveDownload is a download that is running or awaiting import.
type ActiveDownload struct {
	MovieID, SeriesID *int64
	InfoHash          string
	ReleaseTitle      string
	Size              int64
	Status            string
	Paused            bool
	Progress          *torrent.Progress // nil if not in the engine
}

// ActiveDownloads lists the active downloads, newest first. Unlike Queue it
// does not read past downloads or describe titles and peers.
func (s *Service) ActiveDownloads(ctx context.Context) ([]ActiveDownload, error) {
	rows, err := s.store.ListActiveDownloads(ctx)
	if err != nil {
		return nil, fmt.Errorf("list active downloads: %w", err)
	}
	eng := s.engine.CurrentEngine()
	out := make([]ActiveDownload, len(rows))
	for i, r := range rows {
		out[i] = ActiveDownload{
			MovieID: r.MovieID, SeriesID: r.SeriesID, InfoHash: r.InfoHash, ReleaseTitle: r.ReleaseTitle,
			Size: r.Size, Status: r.Status, Paused: r.Paused,
		}
		if eng == nil {
			continue
		}
		if dl, ok := eng.Get(r.InfoHash); ok {
			p := dl.Progress()
			out[i].Progress = &p
		}
	}
	return out, nil
}

// deref returns *p, or 0 for nil (for logging optional ids).
func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// describeItems lists what d is expected to contain: its episode codes, or
// the movies of a multi-movie pack. A download whose title is gone takes
// its name and art from the first movie it still lists.
func (s *Service) describeItems(ctx context.Context, d *Download) error {
	eps, err := s.store.ListDownloadItemEpisodes(ctx, d.ID)
	if err != nil {
		return fmt.Errorf("list download episodes: %w", err)
	}
	for _, e := range eps {
		d.Episodes = append(d.Episodes, fmt.Sprintf("S%02dE%02d", e.Season, e.Episode))
	}
	movies, err := s.store.ListDownloadItemMovies(ctx, d.ID)
	if err != nil {
		return fmt.Errorf("list download movies: %w", err)
	}
	if len(movies) > 1 {
		for _, m := range movies {
			d.Movies = append(d.Movies, movieLabel(m))
		}
	}
	if d.Title == "" && len(movies) > 0 {
		m := movies[0]
		d.Title, d.Year, d.PosterPath, d.BackdropPath = m.Title, int(m.Year), m.PosterPath, media.OptString(m.BackdropPath)
	}
	return nil
}

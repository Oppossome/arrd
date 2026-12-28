package acquire

import (
	"context"
	"fmt"
	"slices"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/store/db"
	"generic-arr-project/internal/torrent"
)

// DownloadFiles is what arrd makes of an unmatched download's files.
type DownloadFiles struct {
	// ReplacesFiles: episodes that have a file get the one from here.
	ReplacesFiles bool
	Files         []DownloadFile
}

// DownloadFile is one video file of an unmatched download.
type DownloadFile struct {
	Path string
	Size int64
	// Number is the episode number in its name, if that gives no season.
	Number *int
	// EpisodeIDs are the episodes it would be imported as; none if arrd
	// can't tell or if LeftOut.
	EpisodeIDs []int64
	MatchedBy  MatchBasis // "" without episodes
	// SuggestedEpisodeID is an episode it may be, for the user to confirm.
	SuggestedEpisodeID *int64
	Reason             string // why it is matched, not matched or left out
	LeftOut            bool   // an extra, or an episode that has a file already
}

// FilePick says which episodes a file of a download holds.
type FilePick struct {
	Path       string
	EpisodeIDs []int64
}

// askForMatches leaves a completed download for the user to match. It stays
// in the engine, so it goes on seeding.
func (s *Service) askForMatches(ctx context.Context, r db.Download, plan importPlan) error {
	msg := matchRequest(plan.toMatch, plan.videos)
	if err := s.store.MarkDownloadNeedsMatch(ctx, db.MarkDownloadNeedsMatchParams{ID: r.ID, Error: &msg}); err != nil {
		return fmt.Errorf("mark as needing matches: %w", err)
	}
	s.log.Warn().Int64("download", r.ID).Str("release", r.ReleaseTitle).Int("files", plan.toMatch).Strs("skipped", plan.skipped).Msg("files need matching to episodes")
	return nil
}

func matchRequest(open, videos int) string {
	switch {
	case videos == 1:
		return "arrd can’t tell which episode its file is."
	case open == videos:
		return "arrd can’t tell which episodes its files are."
	case open == 1:
		return fmt.Sprintf("1 of %d files needs you to say which episode it is.", videos)
	default:
		return fmt.Sprintf("%d of %d files need you to say which episode they are.", open, videos)
	}
}

// unmatchedImport loads an unmatched download to match its files.
func (s *Service) unmatchedImport(ctx context.Context, eng *torrent.Engine, id int64) (seriesImport, *torrent.Download, error) {
	r, err := s.store.GetDownload(ctx, id)
	if err != nil {
		return seriesImport{}, nil, apperr.NotFound(err, "download", id)
	}
	if r.Status != media.DownloadCompleted || !r.NeedsMatch {
		return seriesImport{}, nil, apperr.Conflict("this download has no files to match")
	}
	expected, err := s.store.ListDownloadItemEpisodes(ctx, r.ID)
	if err != nil {
		return seriesImport{}, nil, fmt.Errorf("list download episodes: %w", err)
	}
	if len(expected) == 0 {
		return seriesImport{}, nil, apperr.Conflict("the series was removed from the library")
	}
	dl, err := s.completedTorrent(ctx, eng, r)
	if err != nil {
		return seriesImport{}, nil, err
	}
	si, err := s.loadSeriesImport(ctx, r, importerFiles(dl.Files()), expected)
	return si, dl, err
}

// FilesToMatch lists the video files of an unmatched download with what
// arrd makes of each.
func (s *Service) FilesToMatch(ctx context.Context, id int64) (DownloadFiles, error) {
	if _, err := s.store.GetDownload(ctx, id); err != nil {
		return DownloadFiles{}, apperr.NotFound(err, "download", id)
	}
	var out DownloadFiles
	err := s.engine.WithEngine(func(eng *torrent.Engine) error {
		si, _, err := s.unmatchedImport(ctx, eng, id)
		if err != nil {
			return err
		}
		out.ReplacesFiles = si.download.ReplaceExisting
		for _, m := range si.match(si.names()) {
			out.Files = append(out.Files, si.describe(m))
		}
		return nil
	})
	return out, err
}

func (si seriesImport) describe(m fileMatch) DownloadFile {
	f := DownloadFile{Path: m.file.Path, Size: m.file.Size, MatchedBy: m.by, Reason: m.reason, LeftOut: m.leftOut}
	if m.number > 0 {
		f.Number = &m.number
	}
	if m.suggested != nil {
		f.SuggestedEpisodeID = &m.suggested.ID
	}
	for _, e := range si.wanted(m) {
		f.EpisodeIDs = append(f.EpisodeIDs, e.ID)
	}
	if len(m.episodes) > 0 && len(f.EpisodeIDs) == 0 {
		f.MatchedBy, f.LeftOut = "", true
		f.SuggestedEpisodeID = &m.episodes[0].ID
		f.Reason = "You already have " + episodeCode(m.episodes[0])
	}
	return f
}

// ImportMatched imports files of an unmatched download as the episodes the
// user picked, replacing the files those have. Files without a pick stay in
// the download's folder.
func (s *Service) ImportMatched(ctx context.Context, id int64, picks []FilePick) error {
	if _, err := s.store.GetDownload(ctx, id); err != nil {
		return apperr.NotFound(err, "download", id)
	}
	s.processMu.Lock()
	defer s.processMu.Unlock()
	// Files are being moved: finish even if the user leaves the page.
	ctx = context.WithoutCancel(ctx)
	return s.engine.WithEngine(func(eng *torrent.Engine) error {
		si, dl, err := s.unmatchedImport(ctx, eng, id)
		if err != nil {
			return err
		}
		files, err := si.placePicks(picks)
		if err != nil {
			return err
		}
		return s.importFiles(ctx, dl, si.download, files, nil, si.expected)
	})
}

// placePicks plans the import of the files the user matched.
func (si seriesImport) placePicks(picks []FilePick) ([]fileImport, error) {
	if len(picks) == 0 {
		return nil, apperr.Invalid("files", "match at least one file to an episode")
	}
	taken, used := map[int64]bool{}, map[string]bool{}
	var out []fileImport
	for _, p := range picks {
		i := slices.IndexFunc(si.videos, func(f importer.File) bool { return f.Path == p.Path })
		if i < 0 {
			return nil, apperr.Invalid("files", "%q is not a video file of this download", p.Path)
		}
		if used[p.Path] {
			return nil, apperr.Invalid("files", "%q is listed twice", p.Path)
		}
		used[p.Path] = true
		eps, err := si.pickedEpisodes(p)
		if err != nil {
			return nil, err
		}
		for _, e := range eps {
			if taken[e.ID] {
				return nil, apperr.Invalid("files", "two files can’t both be %s", episodeCode(e))
			}
			taken[e.ID] = true
		}
		out = append(out, si.episodeImport(si.videos[i], eps, func(db.Episode) bool { return false }))
	}
	return out, nil
}

// pickedEpisodes looks up the episodes of p, which must be of one season.
func (si seriesImport) pickedEpisodes(p FilePick) ([]db.Episode, error) {
	var eps []db.Episode
	for _, e := range si.all {
		if slices.Contains(p.EpisodeIDs, e.ID) {
			eps = append(eps, e)
		}
	}
	if len(eps) == 0 || len(eps) != len(p.EpisodeIDs) {
		return nil, apperr.Invalid("files", "%q must be matched to episodes of %s", p.Path, si.series.Title)
	}
	if first, last := eps[0], eps[len(eps)-1]; first.Season != last.Season {
		return nil, apperr.Invalid("files", "%q can’t hold episodes of two seasons", p.Path)
	}
	return eps, nil
}

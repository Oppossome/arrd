package acquire

import (
	"context"
	"fmt"
	"time"

	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/store/db"
	"generic-arr-project/internal/torrent"
)

const (
	// maxSeedTick is the most time one check adds. A longer gap between
	// checks means arrd, its engine or the computer was not running.
	maxSeedTick = time.Minute
	// seedSaveEvery limits writes: a restart loses at most this much.
	seedSaveEvery = time.Minute
)

// seedWatch adds up what a download uploaded and how long it has seeded.
type seedWatch struct {
	lastCheck, lastSave time.Time
	counter             int64 // the engine's upload count at lastCheck
	uploaded            int64
	seeded              time.Duration
	changed             bool // since lastSave
}

func newSeedWatch(now time.Time, uploaded int64, seeded time.Duration) *seedWatch {
	return &seedWatch{lastCheck: now, lastSave: now, uploaded: uploaded, seeded: seeded}
}

// observe updates the watch with the engine's upload count, which starts
// over when the torrent is added again. seeding is false while the download
// is incomplete or offline: that time does not count.
func (w *seedWatch) observe(now time.Time, counter int64, seeding bool) {
	elapsed := min(max(now.Sub(w.lastCheck), 0), maxSeedTick)
	w.lastCheck = now
	if counter < w.counter {
		w.counter = 0
	}
	sent := counter - w.counter
	w.counter = counter
	w.uploaded += sent
	if !seeding {
		elapsed = 0
	}
	w.seeded += elapsed
	w.changed = w.changed || sent > 0 || elapsed > 0
}

func (w *seedWatch) seededSeconds() int64 { return int64(w.seeded / time.Second) }

// limitSeeding applies the upload limit, counts what every download in the
// engine has seeded, and stops those that reached a limit.
func (s *Service) limitSeeding(ctx context.Context, eng *torrent.Engine, online bool) error {
	limits, err := s.settings.SeedingSettings(ctx)
	if err != nil {
		return err
	}
	eng.SetUploadLimit(limits.UploadLimitBytes())
	rows, err := s.store.ListSeedingDownloads(ctx)
	if err != nil {
		return fmt.Errorf("list seeding downloads: %w", err)
	}
	s.forgetSeeds(rows)
	now := s.now()
	for _, r := range rows {
		dl, ok := eng.Get(r.InfoHash)
		if !ok {
			continue
		}
		w, ok := s.seeds[r.ID]
		if !ok {
			w = newSeedWatch(now, r.UploadedBytes, time.Duration(r.SeededSeconds)*time.Second)
			s.seeds[r.ID] = w
		}
		w.observe(now, dl.Uploaded(), online && dl.Complete())
		// Until it is imported, a download is still needed in the engine.
		if r.Status == media.DownloadImported && limits.Reached(w.uploaded, dl.Size(), w.seeded) {
			if err := s.stopSeeding(ctx, eng, r, w); err != nil {
				s.log.Error().Int64("download", r.ID).Err(err).Msg("stop seeding")
			}
		}
	}
	return s.saveSeeds(ctx, now)
}

// stopSeeding removes a download from the engine for good, keeping its data.
func (s *Service) stopSeeding(ctx context.Context, eng *torrent.Engine, r db.ListSeedingDownloadsRow, w *seedWatch) error {
	if err := s.store.StopSeeding(ctx, db.StopSeedingParams{ID: r.ID, UploadedBytes: w.uploaded, SeededSeconds: w.seededSeconds()}); err != nil {
		return fmt.Errorf("record end of seeding: %w", err)
	}
	delete(s.seeds, r.ID)
	if err := s.dropTorrent(ctx, eng, r.InfoHash); err != nil {
		return err
	}
	s.log.Info().Int64("download", r.ID).Int64("uploaded", w.uploaded).Dur("seeded", w.seeded).Msg("seeding limit reached")
	return nil
}

// saveSeeds stores the counts that are due, together: a commit each would
// be slow with many downloads.
func (s *Service) saveSeeds(ctx context.Context, now time.Time) error {
	var due []int64
	for id, w := range s.seeds {
		if w.changed && now.Sub(w.lastSave) >= seedSaveEvery {
			due = append(due, id)
		}
	}
	if len(due) == 0 {
		return nil
	}
	err := s.store.WithTx(ctx, func(q *db.Queries) error {
		for _, id := range due {
			w := s.seeds[id]
			if err := q.SaveSeeding(ctx, db.SaveSeedingParams{ID: id, UploadedBytes: w.uploaded, SeededSeconds: w.seededSeconds()}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("save seeding progress: %w", err)
	}
	for _, id := range due {
		s.seeds[id].lastSave, s.seeds[id].changed = now, false
	}
	return nil
}

// forgetSeeds drops the watches of downloads that were removed.
func (s *Service) forgetSeeds(rows []db.ListSeedingDownloadsRow) {
	present := make(map[int64]bool, len(rows))
	for _, r := range rows {
		present[r.ID] = true
	}
	for id := range s.seeds {
		if !present[id] {
			delete(s.seeds, id)
		}
	}
}

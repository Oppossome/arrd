package acquire

import (
	"context"
	"fmt"
	"time"

	"generic-arr-project/internal/store/db"
	"generic-arr-project/internal/torrent"
)

const (
	// stallAfter is how long a download may go without progress.
	stallAfter = 6 * time.Hour
	// maxStallTick is the most time one check adds. A longer gap between
	// checks means arrd, its engine or the computer was not running.
	maxStallTick = time.Minute
)

// stallWatch measures how long a download has gone without progress.
type stallWatch struct {
	lastCheck time.Time
	haveInfo  bool
	bytes     int64 // the most seen: failed pieces can lower the count
	idle      time.Duration
	saved     time.Duration // idle as last stored
}

func newStallWatch(now time.Time, idle time.Duration, p torrent.Progress) *stallWatch {
	return &stallWatch{lastCheck: now, haveInfo: p.HaveInfo, bytes: p.BytesCompleted, idle: idle, saved: idle}
}

// observe updates the watch. counts is false while the download cannot be
// blamed for standing still: it is paused, or there is no connection.
func (w *stallWatch) observe(now time.Time, p torrent.Progress, counts bool) {
	elapsed := min(max(now.Sub(w.lastCheck), 0), maxStallTick)
	w.lastCheck = now
	if p.BytesCompleted > w.bytes || p.HaveInfo && !w.haveInfo {
		w.bytes, w.haveInfo, w.idle = max(w.bytes, p.BytesCompleted), p.HaveInfo, 0
		return
	}
	if counts {
		w.idle += elapsed
	}
}

// unsaved reports whether idle changed enough to be stored: restarts lose
// less than a minute of it.
func (w *stallWatch) unsaved() bool {
	return w.idle < w.saved || w.idle >= w.saved+time.Minute
}

// checkStall returns a badReleaseError once r has made no progress for too
// long.
func (s *Service) checkStall(ctx context.Context, r db.Download, dl *torrent.Download, online bool) error {
	p, now := dl.Progress(), s.now()
	w, ok := s.stalls[r.ID]
	if !ok {
		w = newStallWatch(now, time.Duration(r.IdleSeconds)*time.Second, p)
		s.stalls[r.ID] = w
	}
	w.observe(now, p, online && !p.Paused)
	if w.unsaved() {
		if err := s.store.SetDownloadIdle(ctx, db.SetDownloadIdleParams{ID: r.ID, IdleSeconds: int64(w.idle / time.Second)}); err != nil {
			return fmt.Errorf("save idle time: %w", err)
		}
		w.saved = w.idle
	}
	if w.idle < stallAfter {
		return nil
	}
	return badRelease("no progress for %d hours", int(stallAfter.Hours()))
}

// forgetStalls drops the watches of downloads that are no longer running.
func (s *Service) forgetStalls(downloading []db.Download) {
	running := make(map[int64]bool, len(downloading))
	for _, r := range downloading {
		running[r.ID] = true
	}
	for id := range s.stalls {
		if !running[id] {
			delete(s.stalls, id)
		}
	}
}

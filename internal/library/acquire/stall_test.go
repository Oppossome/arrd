package acquire

import (
	"testing"
	"time"

	"generic-arr-project/internal/torrent"
)

func TestStallWatch(t *testing.T) {
	start := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return start.Add(time.Duration(minutes) * time.Minute) }
	const saved = 2 * time.Hour
	seen := torrent.Progress{HaveInfo: true, BytesCompleted: 100}
	for name, c := range map[string]struct {
		now    time.Time
		p      torrent.Progress
		counts bool
		want   time.Duration
	}{
		"standing still":            {at(1), seen, true, saved + time.Minute},
		"offline or paused":         {at(1), seen, false, saved},
		"arrd was not running":      {at(600), seen, true, saved + time.Minute},
		"the clock went back":       {at(-600), seen, true, saved},
		"new data":                  {at(1), torrent.Progress{HaveInfo: true, BytesCompleted: 101}, true, 0},
		"a bad piece was discarded": {at(1), torrent.Progress{HaveInfo: true, BytesCompleted: 50}, true, saved + time.Minute},
	} {
		w := newStallWatch(start, saved, seen)
		w.observe(c.now, c.p, c.counts)
		if w.idle != c.want {
			t.Errorf("%s: idle = %s, want %s", name, w.idle, c.want)
		}
	}

	w := newStallWatch(start, saved, torrent.Progress{})
	w.observe(at(1), torrent.Progress{HaveInfo: true}, true)
	if w.idle != 0 || !w.unsaved() {
		t.Errorf("metadata arriving: idle = %s, unsaved %v; want progress to save", w.idle, w.unsaved())
	}
}

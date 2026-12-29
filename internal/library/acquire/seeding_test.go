package acquire

import (
	"testing"
	"time"
)

func TestSeedWatch(t *testing.T) {
	start := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	const saved = 2 * time.Hour
	for name, c := range map[string]struct {
		after        time.Duration
		counter      int64
		seeding      bool
		wantUploaded int64
		wantSeeded   time.Duration
	}{
		"seeding":                   {30 * time.Second, 150, true, 1150, saved + 30*time.Second},
		"downloading or offline":    {30 * time.Second, 150, false, 1150, saved},
		"arrd was not running":      {10 * time.Hour, 100, true, 1100, saved + maxSeedTick},
		"the clock went back":       {-time.Hour, 100, true, 1100, saved},
		"added to the engine again": {30 * time.Second, 40, true, 1140, saved + 30*time.Second},
	} {
		w := newSeedWatch(start, 1000, saved)
		w.observe(start, 100, true)
		w.observe(start.Add(c.after), c.counter, c.seeding)
		if w.uploaded != c.wantUploaded || w.seeded != c.wantSeeded {
			t.Errorf("%s: uploaded %d, seeded %s; want %d, %s", name, w.uploaded, w.seeded, c.wantUploaded, c.wantSeeded)
		}
	}
}

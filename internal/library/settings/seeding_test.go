package settings

import (
	"testing"
	"time"
)

func TestSeedingLimitReached(t *testing.T) {
	for name, c := range map[string]struct {
		limits         SeedingSettings
		uploaded, size int64
		seeded         time.Duration
		want           bool
	}{
		"no limits":              {SeedingSettings{UploadLimitKB: 1}, 1 << 40, 1, 1000 * time.Hour, false},
		"below both":             {SeedingSettings{RatioLimit: 1.5, TimeLimitHours: 2}, 149, 100, time.Hour, false},
		"ratio":                  {SeedingSettings{RatioLimit: 1.5, TimeLimitHours: 2}, 150, 100, time.Hour, true},
		"time":                   {SeedingSettings{RatioLimit: 1.5, TimeLimitHours: 2}, 0, 100, 2 * time.Hour, true},
		"ratio, size is unknown": {SeedingSettings{RatioLimit: 1.5}, 150, 0, 0, false},
	} {
		if got := c.limits.Reached(c.uploaded, c.size, c.seeded); got != c.want {
			t.Errorf("%s: reached = %v, want %v", name, got, c.want)
		}
	}
}

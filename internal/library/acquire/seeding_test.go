package acquire

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"

	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/store/db"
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

// A new engine seeds an imported download whose data is still there, unless
// it reached a limit.
func TestWillSeed(t *testing.T) {
	const name = "Lantern.Bay.2021.1080p.WEB-DL-QUILL.mkv"
	present, gone := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(present, name), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := bencode.Marshal(metainfo.Info{Name: name, PieceLength: 1 << 14, Pieces: make([]byte, 20), Length: 1})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := bencode.Marshal(metainfo.MetaInfo{InfoBytes: info})
	if err != nil {
		t.Fatal(err)
	}
	for label, c := range map[string]struct {
		row  db.Download
		want bool
	}{
		"imported":         {db.Download{Status: media.DownloadImported, CompleteDir: present}, true},
		"moved away":       {db.Download{Status: media.DownloadImported, CompleteDir: gone}, false},
		"limit reached":    {db.Download{Status: media.DownloadImported, CompleteDir: present, SeedingStopped: true}, false},
		"not imported yet": {db.Download{Status: media.DownloadCompleted, CompleteDir: present}, false},
	} {
		c.row.Metainfo = raw
		if got := willSeed(c.row); got != c.want {
			t.Errorf("%s: seeding = %v, want %v", label, got, c.want)
		}
	}
}

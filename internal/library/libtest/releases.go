package libtest

import (
	"bytes"
	"crypto/sha1"
	"fmt"
	"generic-arr-project/internal/torrent"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

// Seeder is a local peer that offers made-up releases.
type Seeder struct{ eng *torrent.Engine }

// NewSeeder starts a seeder.
func NewSeeder(t *testing.T) *Seeder {
	t.Helper()
	eng, err := torrent.New(torrent.Config{StateDir: t.TempDir(), Network: V4Only{}, Seed: true}, QuietLog())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	return &Seeder{eng: eng}
}

// Seed offers a folder called name with sparse files (path -> MiB), and
// returns a magnet link pointing at the seeder.
func (s *Seeder) Seed(t *testing.T, name string, files map[string]int64) string {
	t.Helper()
	dir := t.TempDir()
	WriteRelease(t, dir, name, files)
	return seedPath(t, s.eng, dir, name)
}

// Stalled returns a magnet link for a torrent the seeder is connected for
// but has nothing of, so a download of it never progresses.
func (s *Seeder) Stalled(t *testing.T, name string) string {
	t.Helper()
	magnet := fmt.Sprintf("magnet:?xt=urn:btih:%x&dn=%s", sha1.Sum([]byte(name)), url.QueryEscape(name))
	if _, err := s.eng.AddMagnet(magnet, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	return magnet + "&x.pe=" + url.QueryEscape("127.0.0.1:"+strconv.Itoa(s.eng.ListenPort()))
}

// WriteRelease writes a folder called name with sparse files (path -> MiB)
// into dir, and returns the bytes of its .torrent file.
func WriteRelease(t *testing.T, dir, name string, files map[string]int64) []byte {
	t.Helper()
	for path, mib := range files {
		sparseFile(t, filepath.Join(dir, name, path), mib<<20)
	}
	info := metainfo.Info{PieceLength: 1 << 20}
	if err := info.BuildFromFilePath(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := (&metainfo.MetaInfo{InfoBytes: infoBytes}).Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Offer is a release a FakeOffers site lists.
type Offer struct {
	Title, Magnet string
	SizeMiB       int64
}

// FakeOffers serves the test site with the same offers for every search
// and feed; earlier offers have more seeders.
func FakeOffers(t *testing.T, offers ...Offer) *httptest.Server {
	t.Helper()
	links := map[string]http.HandlerFunc{}
	for i, o := range offers {
		links[fmt.Sprintf("/dl/%d", i)] = RedirectTo(o.Magnet)
	}
	var srv *httptest.Server
	srv = FakeSite(t, func(url.Values) []SiteRow {
		rows := make([]SiteRow, len(offers))
		for i, o := range offers {
			rows[i] = SiteRow{Title: o.Title, Link: fmt.Sprintf("%s/dl/%d", srv.URL, i), Size: o.SizeMiB << 20, Seeders: 100 - i}
		}
		return rows
	}, links)
	return srv
}

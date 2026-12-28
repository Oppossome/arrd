package media_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"generic-arr-project/internal/library/libtest"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/store/db"
	"generic-arr-project/internal/testutil"
)

const (
	announced = `{"id":900020,"title":"Copper Tide","release_date":"2026-11-01","vote_average":6.1}`
	dated     = `{"id":900020,"title":"Copper Tide","release_date":"2026-11-01","vote_average":7.3,
		"release_dates":{"results":[{"iso_3166_1":"QQ","release_dates":[{"type":4,"release_date":"2026-12-01T00:00:00.000Z"}]}]}}`
)

// TestMovieNotOutYet follows a movie that is still in cinemas: arrd waits
// for it, learns its digital release date, and wants it from that day.
func TestMovieNotOutYet(t *testing.T) {
	ctx := context.Background()
	reply := announced
	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { testutil.Write(t, w, reply) }))
	t.Cleanup(tmdb.Close)
	base := t.TempDir()
	env := libtest.NewEnv(t, base, tmdb.URL, libtest.BasicSetup(base), nil)
	now := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	env.SetNow(func() time.Time { return now })
	wanted := func() int {
		t.Helper()
		rows, err := env.Store.ListWantedMovies(ctx, env.Svc.Media.Today())
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}

	m, err := env.Svc.Media.AddMovie(ctx, media.AddMovieInput{TMDBID: 900020})
	if err != nil {
		t.Fatal(err)
	}
	if m.Status != media.MovieUpcoming || m.AvailableFrom == nil || *m.AvailableFrom != "2027-01-30" || wanted() != 0 {
		t.Fatalf("added = %+v, %d wanted; want it upcoming, estimated for 2027-01-30", m, wanted())
	}

	// Until it is out, every refresh reads it again.
	reply = dated
	if err := env.Svc.Media.RefreshMovies(ctx); err != nil {
		t.Fatal(err)
	}
	if m, err = env.Svc.Media.Movie(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if *m.AvailableFrom != "2026-12-01" || m.Rating == nil || *m.Rating != 7.3 || m.Status != media.MovieUpcoming {
		t.Errorf("refreshed = %+v", m)
	}

	now = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if m, _ = env.Svc.Media.Movie(ctx, m.ID); m.Status != media.MovieMissing || wanted() != 1 {
		t.Errorf("on the release day: status %s, %d wanted", m.Status, wanted())
	}
}

func TestRecordFileSizes(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	env := libtest.NewEnv(t, base, libtest.FakeTMDB(t).URL, libtest.BasicSetup(base), nil)
	m, err := env.Svc.Media.AddMovie(ctx, media.AddMovieInput{TMDBID: 900001})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, "Movies", "orchard.mkv")
	if err := env.Store.SetMovieFile(ctx, db.SetMovieFileParams{ID: m.ID, FilePath: &path}); err != nil {
		t.Fatal(err)
	}
	size := func() *int64 {
		t.Helper()
		if err := env.Svc.Media.RecordFileSizes(ctx); err != nil {
			t.Fatal(err)
		}
		got, err := env.Svc.Media.Movie(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.FileSize
	}
	if got := size(); got != nil {
		t.Errorf("size of a file that is not there = %d, want unknown", *got)
	}
	if err := os.WriteFile(path, make([]byte, 1234), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := size(); got == nil || *got != 1234 {
		t.Errorf("size = %v, want 1234", got)
	}
}

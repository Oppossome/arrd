package diskimport_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/diskimport"
	"generic-arr-project/internal/library/libtest"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/testutil"
)

// tmdb knows two movies and a show whose third episode is still to air.
func tmdb(t *testing.T) *httptest.Server {
	t.Helper()
	replies := map[string]string{
		"/movie/900001": `{"id":900001,"title":"The Glass Orchard","release_date":"1999-03-31"}`,
		"/movie/900002": `{"id":900002,"title":"Paper Lanterns","release_date":"2004-05-01"}`,
		"/tv/800001": `{"id":800001,"name":"Harbor Watch","first_air_date":"2019-09-01","status":"Returning Series",
			"seasons":[{"season_number":1,"episode_count":4}]}`,
		"/tv/800001/season/1": `{"season_number":1,"episodes":[
			{"season_number":1,"episode_number":1,"name":"Pilot","air_date":"2019-09-01"},
			{"season_number":1,"episode_number":2,"name":"Low Tide","air_date":"2019-09-08"},
			{"season_number":1,"episode_number":3,"name":"Fog","air_date":"2019-09-15"},
			{"season_number":1,"episode_number":4,"name":"Return","air_date":"2999-01-01"}]}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := strings.ToLower(r.URL.Query().Get("query"))
		switch {
		case replies[r.URL.Path] != "":
			testutil.Write(t, w, replies[r.URL.Path])
		case r.URL.Path == "/search/movie" && query == "the glass orchard":
			testutil.Write(t, w, `{"results":[`+replies["/movie/900001"]+`]}`)
		case r.URL.Path == "/search/tv" && query == "harbor watch":
			testutil.Write(t, w, `{"results":[{"id":800001,"name":"Harbor Watch","first_air_date":"2019-09-01"}]}`)
		case strings.HasPrefix(r.URL.Path, "/search/"):
			testutil.Write(t, w, `{"results":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newEnv(t *testing.T, url string) (*libtest.Env, string) {
	t.Helper()
	base := t.TempDir()
	return libtest.NewEnv(t, base, url, libtest.BasicSetup(base), nil), base
}

// put creates a sparse 60 MiB video.
func put(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.WriteFile(path, nil, 0o600), os.Truncate(path, 60<<20)); err != nil {
		t.Fatal(err)
	}
}

// settle waits for the running scan or import to end.
func settle(t *testing.T, s *diskimport.Service) diskimport.Status {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if st := s.Status(); st.State != diskimport.StateScanning && st.State != diskimport.StateImporting {
			return st
		}
	}
	t.Fatalf("still busy: %+v", s.Status())
	return diskimport.Status{}
}

func scan(t *testing.T, s *diskimport.Service) diskimport.Status {
	t.Helper()
	if _, err := s.Scan(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	return settle(t, s)
}

func TestScanAndImport(t *testing.T) {
	ctx := context.Background()
	env, base := newEnv(t, tmdb(t).URL)
	disk := env.Svc.DiskImport
	orchard := filepath.Join(base, "Movies", "The Glass Orchard (1999)", "The.Glass.Orchard.1999.1080p.BluRay.x264-GRP.mkv")
	mystery := filepath.Join(base, "Movies", "Lampions.mkv")
	first := filepath.Join(base, "TV", "Harbor Watch", "Season 1", "Harbor.Watch.S01E01E02.720p.WEB-DL.mkv")
	extra := filepath.Join(base, "TV", "Harbor Watch", "Season 1", "Harbor.Watch.S01E09.mkv")
	for _, p := range []string{orchard, mystery, first, extra} {
		put(t, p)
	}

	st := scan(t, disk)
	if st.State != diskimport.StateReady || len(st.Items) != 3 || len(st.Problems) != 0 {
		t.Fatalf("scan = %+v", st)
	}
	byPath := map[string]diskimport.Item{}
	for _, i := range st.Items {
		byPath[i.Path] = i
	}
	movie, unknown, show := byPath[filepath.Dir(orchard)], byPath[mystery], byPath[filepath.Join(base, "TV", "Harbor Watch")]
	if movie.Match == nil || movie.Match.TMDBID != 900001 || movie.Doubt != "" || movie.Quality != "Bluray-1080p" || movie.Size != 60<<20 {
		t.Errorf("movie = %+v (match %+v)", movie, movie.Match)
	}
	if unknown.Match != nil || unknown.Doubt == "" {
		t.Errorf("unknown = %+v, want no match and a reason", unknown)
	}
	if show.Match == nil || show.Match.TMDBID != 800001 || show.Episodes != 3 {
		t.Errorf("show = %+v (match %+v)", show, show.Match)
	}

	if _, err := disk.Import([]diskimport.Pick{{ItemID: 99, TMDBID: 1}}, false); err == nil {
		t.Error("importing an item that was not found succeeded")
	}
	picks := []diskimport.Pick{{ItemID: movie.ID, TMDBID: 900001}, {ItemID: unknown.ID, TMDBID: 900002}, {ItemID: show.ID, TMDBID: 800001}}
	if _, err := disk.Import(picks, false); err != nil {
		t.Fatal(err)
	}
	st = settle(t, disk)
	if st.State != diskimport.StateDone || st.Imported != 3 || len(st.Problems) != 1 || st.Problems[0].Path != extra {
		t.Fatalf("import = %+v, want all three and episode 9 left out", st)
	}

	movies, err := env.Svc.Media.Movies(ctx)
	if err != nil || len(movies) != 2 {
		t.Fatalf("movies = %+v, %v", movies, err)
	}
	for _, m := range movies {
		want := map[int64]string{900001: orchard, 900002: mystery}[m.TMDBID]
		if m.Status != media.MovieDownloaded || *m.FilePath != want || m.FileSize == nil || *m.FileSize != 60<<20 {
			t.Errorf("movie = %+v, want its file where it was: %s", m, want)
		}
	}
	series, err := env.Svc.Media.SeriesList(ctx)
	if err != nil || len(series) != 1 {
		t.Fatalf("series = %+v, %v", series, err)
	}
	if s := series[0]; s.SizeOnDisk != 60<<20 || len(s.Seasons) != 1 || s.Seasons[0].Downloaded != 2 || s.Seasons[0].Missing != 0 {
		t.Errorf("series = %+v, want 2 episodes and the missing one not wanted", s)
	}
	for _, p := range []string{orchard, mystery, first, extra} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("file was moved: %v", err)
		}
	}

	// Scanning again finds only what was left out.
	if st = scan(t, disk); len(st.Items) != 1 || st.Items[0].Episodes != 1 || st.AlreadyInLibrary != 2 {
		t.Errorf("second scan = %+v", st)
	}
}

func TestImportGetsMissingEpisodes(t *testing.T) {
	ctx := context.Background()
	env, base := newEnv(t, tmdb(t).URL)
	put(t, filepath.Join(base, "TV", "Harbor Watch", "Harbor.Watch.S01E01.mkv"))
	st := scan(t, env.Svc.DiskImport)
	if len(st.Items) != 1 {
		t.Fatalf("scan = %+v", st)
	}
	if _, err := env.Svc.DiskImport.Import([]diskimport.Pick{{ItemID: st.Items[0].ID, TMDBID: 800001}}, true); err != nil {
		t.Fatal(err)
	}
	settle(t, env.Svc.DiskImport)
	series, err := env.Svc.Media.SeriesList(ctx)
	if err != nil || len(series) != 1 || series[0].Seasons[0].Missing != 2 {
		t.Errorf("series = %+v, %v; want episodes 2 and 3 wanted", series, err)
	}
}

func TestSecondCopyOfAMovieIsDoubted(t *testing.T) {
	env, base := newEnv(t, tmdb(t).URL)
	put(t, filepath.Join(base, "Movies", "A", "The.Glass.Orchard.1999.720p.mkv"))
	put(t, filepath.Join(base, "Movies", "B", "The.Glass.Orchard.1999.1080p.mkv"))
	st := scan(t, env.Svc.DiskImport)
	if len(st.Items) != 2 || st.Items[0].Doubt != "" || st.Items[1].Doubt == "" {
		t.Fatalf("items = %+v, want a doubt about the second", st.Items)
	}
	picks := []diskimport.Pick{{ItemID: st.Items[0].ID, TMDBID: 900001}, {ItemID: st.Items[1].ID, TMDBID: 900001}}
	if _, err := env.Svc.DiskImport.Import(picks, false); err != nil {
		t.Fatal(err)
	}
	if st = settle(t, env.Svc.DiskImport); st.Imported != 1 || len(st.Problems) != 1 {
		t.Errorf("import = %+v, want the second refused", st)
	}
}

func TestScanStopsWhenTMDBIsDown(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	t.Cleanup(down.Close)
	env, base := newEnv(t, down.URL)
	for _, name := range []string{"One", "Two", "Three", "Four"} {
		put(t, filepath.Join(base, "Movies", name+".mkv"))
	}
	st := scan(t, env.Svc.DiskImport)
	if st.State != diskimport.StateIdle || st.Error == "" || len(st.Items) != 0 {
		t.Errorf("scan = %+v, want an error", st)
	}
	var conflict *apperr.ConflictError
	if _, err := env.Svc.DiskImport.Import([]diskimport.Pick{{ItemID: 1, TMDBID: 1}}, false); !errors.As(err, &conflict) {
		t.Errorf("import without a scan = %v, want a conflict", err)
	}
	missing := int64(999)
	if _, err := env.Svc.DiskImport.Scan(context.Background(), &missing); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("scan of an unknown folder = %v, want not found", err)
	}
}

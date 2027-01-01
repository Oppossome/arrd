package seerr

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"generic-arr-project/internal/library/auth"
	"generic-arr-project/internal/library/libtest"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/store/db"
	"generic-arr-project/internal/testutil"
)

// tmdbFixtures are the fake TMDB's answers by path.
var tmdbFixtures = map[string]string{
	"/movie/900001": `{"id":900001,"imdb_id":"tt9999901","title":"The Glass Orchard","original_title":"The Glass Orchard",
		"overview":"Glass trees.","release_date":"1999-03-31","poster_path":"/orchard.jpg","adult":false,"budget":10,"revenue":20,
		"popularity":1.5,"runtime":100,"tagline":"Mind the leaves.","vote_average":7.5,"vote_count":12,"original_language":"en",
		"genres":[{"id":18,"name":"Drama"}],"spoken_languages":[{"iso_639_1":"en","english_name":"English","name":"English"}],
		"belongs_to_collection":{"id":70001,"name":"Orchard Collection","poster_path":"/c.jpg"},
		"credits":{"cast":[{"id":1,"cast_id":2,"name":"Ada Moss","character":"Gardener","profile_path":null}],"crew":[]},
		"external_ids":{"imdb_id":"tt9999901","tvdb_id":null},
		"keywords":{"keywords":[{"id":5,"name":"glass"}]},
		"release_dates":{"results":[{"iso_3166_1":"US","release_dates":[{"type":3,"release_date":"1999-03-31"}]}]},
		"videos":{"results":[{"key":"abc","name":"Trailer","site":"YouTube","type":"Trailer","size":1080}]},
		"watch/providers":{"results":{"US":{"link":"https://example.invalid","flatrate":[{"display_priority":1,"logo_path":"/l.jpg","provider_id":8,"provider_name":"Streamly"}]}}}}`,
	"/tv/800001": `{"id":800001,"name":"Harbor Watch","original_name":"Harbor Watch","first_air_date":"2019-09-01","status":"Returning Series",
		"overview":"Docks.","networks":[{"id":3,"name":"Pier TV","logo_path":"/n.jpg"}],"number_of_seasons":2,
		"seasons":[{"id":10,"season_number":0,"episode_count":1,"name":"Specials"},{"id":11,"season_number":1,"episode_count":2,"name":"Season 1"},{"id":12,"season_number":2,"episode_count":1,"name":"Season 2"}],
		"external_ids":{"tvdb_id":7700001,"imdb_id":"tt9999902"},"keywords":{"results":[{"id":6,"name":"sea"}]},
		"content_ratings":{"results":[{"iso_3166_1":"US","rating":"TV-14"}]},
		"aggregate_credits":{"cast":[{"id":2,"name":"Bo Fern","order":0,"roles":[{"character":"Captain","credit_id":"cr1"}]}]},
		"credits":{"cast":[],"crew":[{"id":4,"name":"Cy Quill","job":"Writer"}]}}`,
	"/tv/800001/season/0": `{"id":10,"season_number":0,"episodes":[{"id":100,"season_number":0,"episode_number":1,"name":"Behind the Docks","air_date":"2019-12-01"}]}`,
	"/tv/800001/season/1": `{"id":11,"season_number":1,"episodes":[{"id":101,"season_number":1,"episode_number":1,"name":"Pilot","air_date":"2019-09-01","still_path":"/s.jpg"},{"id":102,"season_number":1,"episode_number":2,"name":"Low Tide","air_date":"2019-09-08"}]}`,
	"/tv/800001/season/2": `{"id":12,"season_number":2,"episodes":[{"id":103,"season_number":2,"episode_number":1,"name":"Return","air_date":"2020-06-10"}]}`,
	"/search/multi": `{"page":1,"total_pages":1,"total_results":3,"results":[
		{"id":900001,"media_type":"movie","title":"The Glass Orchard","original_title":"The Glass Orchard","overview":"","release_date":"1999-03-31","poster_path":"/orchard.jpg","genre_ids":[18],"adult":false,"popularity":1.5,"original_language":"en"},
		{"id":800001,"media_type":"tv","name":"Harbor Watch","original_name":"Harbor Watch","overview":"","first_air_date":"2019-09-01","poster_path":null,"popularity":2.5,"original_language":"en"},
		{"id":1,"media_type":"person","name":"Ada Moss","profile_path":null,"adult":false,"popularity":0.5,"known_for":[{"id":900001,"media_type":"movie","poster_path":"/orchard.jpg"}]}]}`,
	"/find/7700001":              `{"movie_results":[],"tv_results":[{"id":800001,"name":"Harbor Watch","original_name":"Harbor Watch","overview":"","first_air_date":"2019-09-01","popularity":2.5,"original_language":"en"}],"person_results":[]}`,
	"/discover/movie":            `{"page":2,"total_pages":9,"total_results":170,"results":[{"id":900001,"title":"The Glass Orchard"}]}`,
	"/trending/all/day":          `{"page":1,"total_pages":1,"total_results":1,"results":[{"id":800001,"media_type":"tv","name":"Harbor Watch"}]}`,
	"/genre/movie/list":          `{"genres":[{"id":18,"name":"Drama"}]}`,
	"/person/1":                  `{"id":1,"name":"Ada Moss","known_for_department":"Acting"}`,
	"/person/1/combined_credits": `{"id":1,"cast":[{"id":900001,"media_type":"movie","title":"The Glass Orchard","credit_id":"x"}],"crew":[]}`,
	"/collection/70001":          `{"id":70001,"name":"Orchard Collection","parts":[{"id":900002,"title":"Later","release_date":"2005-01-01"},{"id":900001,"title":"The Glass Orchard","release_date":"1999-03-31"}]}`,
}

type testAPI struct {
	t   *testing.T
	url string
	env *libtest.Env
	// lastTMDB is the query of the latest TMDB request.
	lastTMDB func() string
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	queries := make(chan string, 1000)
	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, found := tmdbFixtures[r.URL.Path]
		if !found {
			http.NotFound(w, r)
			return
		}
		queries <- r.URL.RawQuery
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(tmdb.Close)
	base := t.TempDir()
	env := libtest.NewEnv(t, base, tmdb.URL, libtest.BasicSetup(base), nil)
	h, err := New(env.Svc, libtest.QuietLog())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &testAPI{t: t, url: srv.URL + "/api/v1", env: env, lastTMDB: func() string {
		last := ""
		for {
			select {
			case last = <-queries:
			default:
				return last
			}
		}
	}}
}

// send makes a request with headers and returns the response, its body read.
func (a *testAPI) send(method, path, body string, headers map[string]string) (*http.Response, any) {
	a.t.Helper()
	req, err := http.NewRequest(method, a.url+path, strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer testutil.Close(a.t, resp.Body)
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	var out any
	if len(raw) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber() // prints ids as they were sent
		if err := dec.Decode(&out); err != nil {
			a.t.Fatalf("%s %s: %v in %s", method, path, err, raw)
		}
	}
	return resp, out
}

// call makes a request with the API key and expects status.
func (a *testAPI) call(method, path, body string, status int) any {
	a.t.Helper()
	resp, out := a.send(method, path, body, map[string]string{"X-Api-Key": a.env.APIKey})
	if resp.StatusCode != status {
		a.t.Fatalf("%s %s = %d %v, want %d", method, path, resp.StatusCode, out, status)
	}
	return out
}

func (a *testAPI) get(path string) any { a.t.Helper(); return a.call("GET", path, "", http.StatusOK) }

// at follows a path of field names and list indexes into decoded JSON.
func at(t *testing.T, v any, path ...any) any {
	t.Helper()
	for _, step := range path {
		switch s := step.(type) {
		case string:
			o, isObject := v.(map[string]any)
			if !isObject {
				t.Fatalf("%v: %v is not an object", path, v)
			}
			v = o[s]
		case int:
			l, isList := v.([]any)
			if !isList || s >= len(l) {
				t.Fatalf("%v: no item %d in %v", path, s, v)
			}
			v = l[s]
		}
	}
	return v
}

func expect(t *testing.T, v any, want any, path ...any) {
	t.Helper()
	if got := at(t, v, path...); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%v = %v, want %v", path, got, want)
	}
}

func TestAuthentication(t *testing.T) {
	a := newTestAPI(t)
	key := a.env.APIKey
	login := `{"email":"admin@arrd.local","password":"` + libtest.TestPassword + `"}`

	for name, headers := range map[string]map[string]string{
		"no credentials": {}, "wrong key": {"X-Api-Key": "nope"}, "another user": {"X-Api-Key": key, "X-Api-User": "2"},
	} {
		// Clients tell a bad key by 403.
		if resp, _ := a.send("GET", "/auth/me", "", headers); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s = %d, want 403", name, resp.StatusCode)
		}
	}
	if resp, body := a.send("GET", "/status", "", nil); resp.StatusCode != http.StatusOK || at(t, body, "version") != apiVersion {
		t.Errorf("public status = %d %v", resp.StatusCode, body)
	}
	if resp, _ := a.send("GET", "/auth/me", "", map[string]string{"X-Api-Key": key, "X-Api-User": "1"}); resp.StatusCode != http.StatusOK {
		t.Errorf("key = %d", resp.StatusCode)
	}
	if resp, _ := a.send("POST", "/auth/local", `{"email":"admin","password":"wrong"}`, nil); resp.StatusCode != http.StatusForbidden {
		t.Errorf("wrong password = %d, want 403", resp.StatusCode)
	}

	for _, path := range []string{"/auth/local", "/auth/jellyfin"} {
		resp, body := a.send("POST", path, login, nil)
		if resp.StatusCode != http.StatusOK || len(resp.Cookies()) != 1 {
			t.Fatalf("%s = %d %v", path, resp.StatusCode, body)
		}
		expect(t, body, 1, "id")
		cookie := map[string]string{"Cookie": resp.Cookies()[0].Name + "=" + resp.Cookies()[0].Value}
		if resp, _ := a.send("GET", "/auth/me", "", cookie); resp.StatusCode != http.StatusOK {
			t.Errorf("session = %d", resp.StatusCode)
		}
		cookie["Origin"] = "https://evil.invalid"
		if resp, _ := a.send("DELETE", "/request/2", "", cookie); resp.StatusCode != http.StatusForbidden {
			t.Errorf("cross-origin delete = %d, want 403", resp.StatusCode)
		}
		delete(cookie, "Origin")
		a.send("POST", "/auth/logout", "", cookie)
		if resp, _ := a.send("GET", "/auth/me", "", cookie); resp.StatusCode != http.StatusForbidden {
			t.Errorf("after logout = %d, want 403", resp.StatusCode)
		}
	}
}

func TestWebSessionIsNotAccepted(t *testing.T) {
	a := newTestAPI(t)
	token, _, err := a.env.Svc.Auth.Login(context.Background(), "admin", libtest.TestPassword, "test")
	if err != nil {
		t.Fatal(err)
	}
	if resp, _ := a.send("GET", "/auth/me", "", map[string]string{"Cookie": "arrd_session=" + token}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("web UI cookie = %d, want 403", resp.StatusCode)
	}
}

func TestSetupRequired(t *testing.T) {
	base := t.TempDir()
	env := libtest.NewEnv(t, base, "http://tmdb.invalid", nil, nil)
	h, err := New(env.Svc, libtest.QuietLog())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/status", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("before setup = %d, want 503", w.Code)
	}
}

func TestMovieRequestLifecycle(t *testing.T) {
	a := newTestAPI(t)
	const body = `{"mediaType":"movie","mediaId":900001}`

	created := a.call("POST", "/request", body, http.StatusCreated)
	expect(t, created, requestApproved, "status")
	expect(t, created, "movie", "type")
	expect(t, created, 900001, "media", "tmdbId")
	expect(t, created, mediaProcessing, "media", "status")
	expect(t, created, "admin", "requestedBy", "displayName")
	id := fmt.Sprint(at(t, created, "id"))

	expect(t, a.call("POST", "/request", body, http.StatusConflict), "The Glass Orchard has already been requested", "message")
	expect(t, a.get("/request/"+id), id, "id")
	expect(t, a.call("POST", "/request/"+id+"/approve", "", http.StatusOK), requestApproved, "status")
	a.call("PUT", "/request/"+id, `{}`, http.StatusConflict)
	expect(t, a.get("/user/1"), 1, "requestCount")

	details := a.get("/movie/900001")
	expect(t, details, mediaProcessing, "mediaInfo", "status")
	expect(t, details, id, "mediaInfo", "requests", 0, "id")

	movies, err := a.env.Svc.Media.Movies(context.Background())
	if err != nil || len(movies) != 1 {
		t.Fatalf("library = %v, %v", movies, err)
	}
	path, quality, size := "/m.mkv", "1080p", int64(5)
	if err := a.env.Store.SetMovieFile(context.Background(), db.SetMovieFileParams{ID: movies[0].ID, FilePath: &path, FileQuality: &quality, FileSize: &size}); err != nil {
		t.Fatal(err)
	}
	expect(t, a.get("/request/"+id), requestCompleted, "status")
	expect(t, a.get("/media?filter=allavailable&sort=mediaAdded"), mediaAvailable, "results", 0, "status")
	count := a.get("/request/count")
	expect(t, count, 1, "available")
	expect(t, count, 1, "completed")
	expect(t, count, 0, "approved")

	// Deleting the request keeps the movie and its file.
	a.call("DELETE", "/request/"+id, "", http.StatusNoContent)
	a.call("GET", "/request/"+id, "", http.StatusNotFound)
	movie, err := a.env.Svc.Media.Movie(context.Background(), movies[0].ID)
	if err != nil || movie.Monitored || movie.FilePath == nil {
		t.Errorf("movie after delete = %+v, %v", movie, err)
	}
	a.call("POST", "/request", body, http.StatusConflict) // it is downloaded
}

func TestDeclinedMovieCanBeRequestedAgain(t *testing.T) {
	a := newTestAPI(t)
	const body = `{"mediaType":"movie","mediaId":900001}`
	id := fmt.Sprint(at(t, a.call("POST", "/request", body, http.StatusCreated), "id"))
	expect(t, a.call("POST", "/request/"+id+"/decline", "", http.StatusOK), requestDeclined, "status")
	expect(t, a.get("/request/count"), 0, "total")
	if info := at(t, a.get("/movie/900001"), "mediaInfo"); info != nil {
		t.Errorf("mediaInfo of a declined movie = %v, want none", info)
	}
	a.call("POST", "/request", body, http.StatusCreated)
}

// monitoredSeasons are the seasons of the only series that arrd looks for.
func (a *testAPI) monitoredSeasons() []int {
	a.t.Helper()
	series, err := a.env.Svc.Media.SeriesList(context.Background())
	if err != nil || len(series) != 1 {
		a.t.Fatalf("series = %v, %v", series, err)
	}
	out := []int{}
	for _, s := range series[0].Seasons {
		if series[0].Monitored && s.Monitored == s.Episodes {
			out = append(out, s.Number)
		}
	}
	return out
}

func TestSeriesRequestsMonitorOnlyTheirSeasons(t *testing.T) {
	a := newTestAPI(t)
	request := func(seasons string, status int) any {
		t.Helper()
		return a.call("POST", "/request", `{"mediaType":"tv","mediaId":800001,"seasons":`+seasons+`}`, status)
	}

	// Nothing is added for a request that cannot be met.
	expect(t, request(`[7]`, http.StatusAccepted), 202, "status")
	if list, err := a.env.Svc.Media.SeriesList(context.Background()); err != nil || len(list) != 0 {
		t.Fatalf("series after an empty request = %v, %v", list, err)
	}

	created := request(`[2]`, http.StatusCreated)
	expect(t, created, 7700001, "media", "tvdbId")
	expect(t, created, 1, "seasonCount")
	expect(t, created, 2, "seasons", 0, "seasonNumber")
	expect(t, a.monitoredSeasons(), []int{2})
	request(`[2]`, http.StatusAccepted)

	expect(t, request(`"all"`, http.StatusCreated), 2, "seasonCount")
	expect(t, a.monitoredSeasons(), []int{1, 2})

	// Requesting one season again does not bring back the others.
	a.call("DELETE", "/request/"+fmt.Sprint(at(t, created, "id")), "", http.StatusNoContent)
	expect(t, a.monitoredSeasons(), []int{})
	request(`[1]`, http.StatusCreated)
	expect(t, a.monitoredSeasons(), []int{1})
	details := a.get("/tv/800001")
	expect(t, details, mediaUnknown, "mediaInfo", "seasons", 2, "status")
	expect(t, details, 1, "mediaInfo", "requests", 0, "seasons", 0, "seasonNumber")
}

func TestInvalidRequests(t *testing.T) {
	a := newTestAPI(t)
	for body, status := range map[string]int{
		`{"mediaType":"book","mediaId":1}`:                             http.StatusBadRequest,
		`{"mediaType":"movie"}`:                                        http.StatusBadRequest,
		`{"mediaType":"movie","mediaId":404}`:                          http.StatusBadRequest,
		`{"mediaType":"tv","mediaId":404,"seasons":"all"}`:             http.StatusNotFound,
		`{"mediaType":"tv","mediaId":800001}`:                          http.StatusBadRequest,
		`{"mediaType":"tv","mediaId":800001,"seasons":"some"}`:         http.StatusBadRequest,
		`{"mediaType":"movie","mediaId":900001,"is4k":true}`:           http.StatusForbidden,
		`{"mediaType":"movie","mediaId":900001,"userId":2}`:            http.StatusNotFound,
		`{"mediaType":"movie","mediaId":900001,"rootFolder":"/other"}`: http.StatusBadRequest,
		`not json`: http.StatusBadRequest,
	} {
		if msg := at(t, a.call("POST", "/request", body, status), "message"); msg == nil || msg == "" {
			t.Errorf("%s: no message", body)
		}
	}
	expect(t, a.get("/request/count"), 0, "total")
}

func TestRequestListFiltersAndPages(t *testing.T) {
	a := newTestAPI(t)
	a.call("POST", "/request", `{"mediaType":"movie","mediaId":900001}`, http.StatusCreated)
	a.call("POST", "/request", `{"mediaType":"tv","mediaId":800001,"seasons":[1]}`, http.StatusCreated)
	for query, want := range map[string]int{
		"": 2, "?filter=all": 2, "?filter=pending": 0, "?filter=approved": 2, "?filter=processing": 2, "?filter=available": 0,
		"?filter=failed": 0, "?mediaType=tv": 1, "?requestedBy=1": 2, "?requestedBy=9": 0,
	} {
		expect(t, a.get("/request"+query), want, "pageInfo", "results")
	}
	second := a.get("/request?take=1&skip=1")
	expect(t, second, map[string]any{"page": 2, "pageSize": 1, "pages": 2, "results": 2}, "pageInfo")
	if n := len(at(t, second, "results").([]any)); n != 1 {
		t.Errorf("second page has %d results", n)
	}
	if n := len(at(t, a.get("/request?skip=50"), "results").([]any)); n != 0 {
		t.Errorf("page past the end has %d results", n)
	}
	expect(t, a.get(fmt.Sprintf("/user?take=%d&skip=0&sort=created", 1<<31-1)), 1, "results", 0, "id")
	a.call("GET", "/request?take=x", "", http.StatusBadRequest)
}

func TestSearch(t *testing.T) {
	a := newTestAPI(t)
	a.call("POST", "/request", `{"mediaType":"movie","mediaId":900001}`, http.StatusCreated)

	for _, query := range []string{"/search?query=glass%20orchard&page=1&language=en", "/search/?query=glass%2520orchard"} {
		found := a.get(query)
		if q := a.lastTMDB(); !strings.Contains(q, "query=glass+orchard") {
			t.Errorf("%s searched TMDB for %s", query, q)
		}
		expect(t, found, 3, "totalResults")
		expect(t, found, "/orchard.jpg", "results", 0, "posterPath")
		expect(t, found, mediaProcessing, "results", 0, "mediaInfo", "status")
		expect(t, found, "tv", "results", 1, "mediaType")
		expect(t, found, nil, "results", 1, "mediaInfo")
		expect(t, found, "movie", "results", 2, "knownFor", 0, "mediaType")
	}
	byTVDB := a.get("/search?query=tvdb:7700001")
	expect(t, byTVDB, 800001, "results", 0, "id")
	expect(t, byTVDB, "tv", "results", 0, "mediaType")
	byTMDB := a.get("/search?query=tmdb:900001")
	expect(t, byTMDB, 1, "totalResults")
	expect(t, byTMDB, "[18]", "results", 0, "genreIds")
	a.call("GET", "/search", "", http.StatusBadRequest)
}

func TestTitleDetails(t *testing.T) {
	a := newTestAPI(t)
	movie := a.get("/movie/900001")
	expect(t, movie, "tt9999901", "imdbId")
	expect(t, movie, "Orchard Collection", "collection", "name")
	expect(t, movie, "https://www.youtube.com/watch?v=abc", "relatedVideos", 0, "url")
	expect(t, movie, "glass", "keywords", 0, "name")
	expect(t, movie, 2, "credits", "cast", 0, "castId")
	expect(t, movie, "US", "watchProviders", 0, "iso_3166_1")
	expect(t, movie, "Streamly", "watchProviders", 0, "flatrate", 0, "name")
	expect(t, movie, "1999-03-31", "releases", "results", 0, "release_dates", 0, "release_date")
	expect(t, movie, "English", "spokenLanguages", 0, "englishName")

	tv := a.get("/tv/800001")
	expect(t, tv, "Captain", "credits", "cast", 0, "character")
	expect(t, tv, "Writer", "credits", "crew", 0, "job")
	expect(t, tv, 7700001, "externalIds", "tvdbId")
	expect(t, tv, "sea", "keywords", 0, "name")
	expect(t, tv, 2, "seasons", 1, "episodeCount")
	expect(t, tv, "TV-14", "contentRatings", "results", 0, "rating")
	expect(t, a.get("/tv/800001/season/1"), "/s.jpg", "episodes", 0, "stillPath")
	expect(t, a.get("/person/1"), "Acting", "knownForDepartment")
	expect(t, a.get("/person/1/combined_credits"), "x", "cast", 0, "creditId")
	expect(t, a.get("/collection/70001"), 900001, "parts", 0, "id")

	a.call("GET", "/movie/404", "", http.StatusNotFound)
	a.call("GET", "/movie/abc", "", http.StatusNotFound)
	a.call("GET", "/movie/900001/ratings", "", http.StatusNotFound)
}

func TestDiscover(t *testing.T) {
	a := newTestAPI(t)
	page := a.get("/discover/movies?page=2&genre=18&sortBy=vote_average.desc&language=all&primaryReleaseDateGte=2020-01-02T00:00:00.000Z")
	expect(t, page, 9, "totalPages")
	expect(t, page, "movie", "results", 0, "mediaType")
	q := a.lastTMDB()
	for _, want := range []string{"page=2", "with_genres=18", "sort_by=vote_average.desc", "primary_release_date.gte=2020-01-02&"} {
		if !strings.Contains(q, want) {
			t.Errorf("TMDB query %s lacks %s", q, want)
		}
	}
	if strings.Contains(q, "original_language") {
		t.Errorf("TMDB query %s filters by language", q)
	}
	a.get("/discover/movies/studio/42")
	if q := a.lastTMDB(); !strings.Contains(q, "with_companies=42") {
		t.Errorf("studio query = %s", q)
	}
	expect(t, a.get("/discover/trending"), "tv", "results", 0, "mediaType")
	expect(t, a.get("/genres/movie"), "Drama", 0, "name")
	expect(t, a.get("/discover/genreslider/movie"), "[]", 0, "backdrops")
}

func TestServersOfferTheRootFolders(t *testing.T) {
	a := newTestAPI(t)
	server := a.get("/service/radarr")
	expect(t, server, 0, 0, "id")
	expect(t, server, false, 0, "is4k")
	details := a.get("/service/radarr/0")
	folder := at(t, details, "rootFolders", 0, "path").(string)
	expect(t, server, folder, 0, "activeDirectory")
	expect(t, details, "arrd", "profiles", 0, "name")
	a.call("GET", "/service/radarr/1", "", http.StatusNotFound)

	created := a.call("POST", "/request", fmt.Sprintf(`{"mediaType":"movie","mediaId":900001,"serverId":0,"profileId":1,"rootFolder":%q}`, folder), http.StatusCreated)
	expect(t, created, folder, "rootFolder")
}

func TestFixedEndpoints(t *testing.T) {
	a := newTestAPI(t)
	for _, path := range []string{
		"/settings/public", "/settings/main", "/settings/about", "/settings/radarr", "/settings/sonarr", "/settings/discover",
		"/settings/notifications/webhook", "/user/1/quota", "/user/1/requests", "/user/1/watchlist", "/user/1/settings/permissions",
		"/user/1/settings/notifications", "/user/jellyfin/abc", "/discover/watchlist", "/issue", "/issue/count",
	} {
		a.get(path)
	}
	a.call("GET", "/user/2", "", http.StatusNotFound)
	expect(t, a.call("GET", "/nonsense", "", http.StatusNotFound), "arrd does not support this Seerr endpoint", "message")
}

func TestSeriesStatus(t *testing.T) {
	season := func(n, episodes, downloaded, monitored int) media.SeasonStatus {
		return media.SeasonStatus{Number: n, Episodes: episodes, Downloaded: downloaded, Monitored: monitored}
	}
	for name, tc := range map[string]struct {
		seasons        []media.SeasonStatus
		media, request int
	}{
		"complete, specials missing": {[]media.SeasonStatus{season(0, 2, 0, 0), season(1, 3, 3, 3)}, mediaAvailable, requestCompleted},
		"one season left":            {[]media.SeasonStatus{season(1, 3, 3, 3), season(2, 3, 0, 3)}, mediaPartiallyAvailable, requestApproved},
		"requested season complete":  {[]media.SeasonStatus{season(1, 3, 3, 3), season(2, 3, 0, 0)}, mediaPartiallyAvailable, requestCompleted},
		"nothing yet":                {[]media.SeasonStatus{season(1, 3, 0, 3)}, mediaProcessing, requestApproved},
	} {
		got := seriesTitle(media.Series{ID: 1, Monitored: true, Seasons: tc.seasons})
		if got.status != tc.media || got.requestStatus() != tc.request {
			t.Errorf("%s: media %d request %d, want %d and %d", name, got.status, got.requestStatus(), tc.media, tc.request)
		}
	}
}

func TestActiveDownloadsAreListed(t *testing.T) {
	a := newTestAPI(t)
	ctx := context.Background()
	a.call("POST", "/request", `{"mediaType":"movie","mediaId":900001}`, http.StatusCreated)
	movies, err := a.env.Svc.Media.Movies(ctx)
	if err != nil || len(movies) != 1 {
		t.Fatalf("library = %v, %v", movies, err)
	}
	const release = "The.Glass.Orchard.1999.1080p-FAKEGRP"
	magnet := "magnet:?xt=urn:btih:00000000000000000000000000000000000000aa"
	dl, err := a.env.Store.CreateDownload(ctx, db.CreateDownloadParams{
		MovieID: &movies[0].ID, InfoHash: "00000000000000000000000000000000000000aa", ReleaseTitle: release,
		Quality: "1080p", Size: 700, Magnet: &magnet, IncompleteDir: t.TempDir(), CompleteDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	status := func() any { return at(t, a.get("/movie/900001"), "mediaInfo", "downloadStatus") }

	expect(t, status(), release, 0, "title")
	expect(t, status(), "downloading", 0, "status")
	expect(t, status(), 700, 0, "sizeLeft")
	if err := a.env.Store.MarkDownloadCompleted(ctx, dl.ID); err != nil {
		t.Fatal(err)
	}
	expect(t, status(), 0, 0, "sizeLeft")
	if err := a.env.Store.MarkDownloadImported(ctx, dl.ID); err != nil {
		t.Fatal(err)
	}
	if got := status().([]any); len(got) != 0 {
		t.Errorf("downloads after import = %v, want none", got)
	}
}

func TestRetry(t *testing.T) {
	a := newTestAPI(t)
	id := fmt.Sprint(at(t, a.call("POST", "/request", `{"mediaType":"movie","mediaId":900001}`, http.StatusCreated), "id"))
	expect(t, a.call("POST", "/request/"+id+"/retry", "", http.StatusOK), id, "id")
	a.call("POST", "/request/9999/retry", "", http.StatusNotFound)
}

// signIn returns the headers of a Seerr client signed in as a new requester.
func (a *testAPI) signIn(name string) map[string]string {
	a.t.Helper()
	const password = "a long password"
	if _, err := a.env.Svc.Auth.CreateUser(context.Background(), auth.NewUser{Username: name, Password: password, Role: auth.RoleRequester}); err != nil {
		a.t.Fatal(err)
	}
	resp, body := a.send("POST", "/auth/local", `{"email":"`+name+`@arrd.local","password":"`+password+`"}`, nil)
	if resp.StatusCode != http.StatusOK || len(resp.Cookies()) != 1 {
		a.t.Fatalf("sign in = %d %v", resp.StatusCode, body)
	}
	expect(a.t, body, permissionRequest, "permissions")
	return map[string]string{"Cookie": resp.Cookies()[0].Name + "=" + resp.Cookies()[0].Value}
}

func TestRequesterWaitsForApproval(t *testing.T) {
	a := newTestAPI(t)
	ana := a.signIn("ana")

	resp, created := a.send("POST", "/request", `{"mediaType":"movie","mediaId":900001}`, ana)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("request = %d %v", resp.StatusCode, created)
	}
	expect(t, created, requestPending, "status")
	expect(t, created, mediaPending, "media", "status")
	expect(t, created, "ana", "requestedBy", "displayName")
	id := fmt.Sprint(at(t, created, "id"))

	if resp, _ := a.send("POST", "/request/"+id+"/approve", "", ana); resp.StatusCode != http.StatusForbidden {
		t.Errorf("requester approving = %d, want 403", resp.StatusCode)
	}
	expect(t, a.get("/request/count"), 1, "pending")
	expect(t, a.get("/movie/900001"), mediaPending, "mediaInfo", "status")

	expect(t, a.call("POST", "/request/"+id+"/approve", "", http.StatusOK), requestApproved, "status")
	expect(t, a.get("/request/count"), 0, "pending")
	expect(t, a.get("/request"), "ana", "results", 0, "requestedBy", "displayName")
	if resp, mine := a.send("GET", "/request", "", ana); resp.StatusCode != http.StatusOK {
		t.Errorf("own requests = %d", resp.StatusCode)
	} else {
		expect(t, mine, 1, "pageInfo", "results")
	}
}

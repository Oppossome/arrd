package requests_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/auth"
	"generic-arr-project/internal/library/libtest"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/requests"
)

var tmdbFixtures = map[string]string{
	"/movie/900001": `{"id":900001,"title":"The Glass Orchard","original_title":"The Glass Orchard","release_date":"1999-03-31"}`,
	"/tv/800001": `{"id":800001,"name":"Harbor Watch","original_name":"Harbor Watch","first_air_date":"2019-09-01",
		"seasons":[{"season_number":1},{"season_number":2}],"external_ids":{}}`,
	"/tv/800001/season/1": `{"season_number":1,"episodes":[{"season_number":1,"episode_number":1,"name":"Pilot","air_date":"2019-09-01"}]}`,
	"/tv/800001/season/2": `{"season_number":2,"episodes":[{"season_number":2,"episode_number":1,"name":"Return","air_date":"2020-06-10"}]}`,
}

var (
	movie = requests.Ref{MediaType: requests.Movie, TMDBID: 900001}
	show  = requests.Ref{MediaType: requests.TV, TMDBID: 800001}
)

type fixture struct {
	env             *libtest.Env
	admin, ana, ben auth.User
	t               *testing.T
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, found := tmdbFixtures[r.URL.Path]
		if !found {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(tmdb.Close)
	base := t.TempDir()
	env := libtest.NewEnv(t, base, tmdb.URL, libtest.BasicSetup(base), nil)
	f := fixture{t: t, env: env}
	var err error
	if f.admin, err = env.Svc.Auth.FirstAdmin(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.ana, f.ben = f.requester("ana", false), f.requester("ben", false)
	return f
}

func (f fixture) requester(name string, auto bool) auth.User {
	f.t.Helper()
	u, err := f.env.Svc.Auth.CreateUser(context.Background(), auth.NewUser{
		Username: name, Password: "a long password", Role: auth.RoleRequester, AutoApprove: auto,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return u
}

func (f fixture) submit(u auth.User, ref requests.Ref, seasons ...int) {
	f.t.Helper()
	if err := f.env.Svc.Requests.Submit(context.Background(), u, requests.Input{Ref: ref, Seasons: seasons}); err != nil {
		f.t.Fatalf("submit by %s: %v", u.Username, err)
	}
}

func (f fixture) list(u auth.User) []requests.Request {
	f.t.Helper()
	out, err := f.env.Svc.Requests.List(context.Background(), u)
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f fixture) movies() []media.Movie {
	f.t.Helper()
	out, err := f.env.Svc.Media.Movies(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func TestPendingRequestStaysOutOfTheLibrary(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.submit(f.ana, movie)
	f.submit(f.ben, movie)

	if got := f.movies(); len(got) != 0 {
		t.Fatalf("library = %+v, want nothing before approval", got)
	}
	all := f.list(f.admin)
	if len(all) != 1 || all[0].Status != requests.Pending || !slices.Equal(all[0].Requesters, []string{"ana", "ben"}) {
		t.Fatalf("queue = %+v", all)
	}
	if own := f.list(f.ben); len(own) != 1 || !slices.Equal(own[0].Requesters, []string{"ben"}) {
		t.Errorf("ben sees %+v", own)
	}
	var conflict *apperr.ConflictError
	if err := f.env.Svc.Requests.Submit(ctx, f.ana, requests.Input{Ref: movie}); !errors.As(err, &conflict) {
		t.Errorf("asking twice = %v, want a conflict", err)
	}

	if err := f.env.Svc.Requests.Approve(ctx, movie, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.movies(); len(got) != 1 || !got[0].Monitored {
		t.Fatalf("library = %+v", got)
	}
	if all := f.list(f.admin); len(all) != 1 || all[0].Status != requests.Approved || len(all[0].Requesters) != 2 {
		t.Errorf("after approval = %+v", all)
	}

	// Removing the title removes the request, which can be made again.
	if err := f.env.Svc.Media.DeleteMovie(ctx, f.movies()[0].ID); err != nil {
		t.Fatal(err)
	}
	if all := f.list(f.admin); len(all) != 0 {
		t.Errorf("after removal = %+v", all)
	}
	f.submit(f.ana, movie)
}

func TestCancelRemovesOnlyTheCaller(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.submit(f.ana, movie)
	f.submit(f.ben, movie)
	if err := f.env.Svc.Requests.Cancel(ctx, f.ana.ID, movie); err != nil {
		t.Fatal(err)
	}
	if all := f.list(f.admin); len(all) != 1 || !slices.Equal(all[0].Requesters, []string{"ben"}) {
		t.Errorf("queue = %+v", all)
	}
	if err := f.env.Svc.Requests.Cancel(ctx, f.ana.ID, movie); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("cancelling again = %v", err)
	}
}

func TestDeclinedCanBeRequestedAgain(t *testing.T) {
	f := newFixture(t)
	f.submit(f.ana, movie)
	if err := f.env.Svc.Requests.Decline(context.Background(), movie); err != nil {
		t.Fatal(err)
	}
	if own := f.list(f.ana); len(own) != 1 || own[0].Status != requests.Declined {
		t.Fatalf("ana sees %+v", own)
	}
	f.submit(f.ana, movie)
	if own := f.list(f.ana); len(own) != 1 || own[0].Status != requests.Pending {
		t.Errorf("ana sees %+v", own)
	}
}

func TestApprovingSomeSeasonsDeclinesTheRest(t *testing.T) {
	f := newFixture(t)
	f.submit(f.ana, show, 1, 2)
	f.submit(f.ben, show, 2)
	if err := f.env.Svc.Requests.Approve(context.Background(), show, []int{1}); err != nil {
		t.Fatal(err)
	}
	statuses := map[requests.Status][]int{}
	for _, r := range f.list(f.admin) {
		for _, s := range r.Seasons {
			statuses[r.Status] = append(statuses[r.Status], s.Number)
		}
	}
	if !slices.Equal(statuses[requests.Approved], []int{1}) || !slices.Equal(statuses[requests.Declined], []int{2}) {
		t.Errorf("seasons by status = %v", statuses)
	}
}

func TestAutoApproveApprovesWhatItAsksFor(t *testing.T) {
	f := newFixture(t)
	f.submit(f.ana, show, 1, 2)
	f.submit(f.requester("cleo", true), show, 1)

	for _, r := range f.list(f.ana) {
		want := requests.Pending
		if r.Seasons[0].Number == 1 {
			want = requests.Approved
		}
		if r.Status != want {
			t.Errorf("season %d is %s, want %s", r.Seasons[0].Number, r.Status, want)
		}
	}
	series, err := f.env.Svc.Media.SeriesList(context.Background())
	if err != nil || len(series) != 1 || series[0].Seasons[0].Monitored == 0 || series[0].Seasons[1].Monitored != 0 {
		t.Errorf("series = %+v, %v", series, err)
	}
}

func TestLastAdminCannotBeDeleted(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var conflict *apperr.ConflictError
	if err := f.env.Svc.Auth.DeleteUser(ctx, f.admin.ID); !errors.As(err, &conflict) {
		t.Errorf("deleting the last admin = %v", err)
	}
	f.submit(f.ana, movie)
	if err := f.env.Svc.Auth.DeleteUser(ctx, f.ana.ID); err != nil {
		t.Fatal(err)
	}
	if all := f.list(f.admin); len(all) != 0 {
		t.Errorf("requests of a deleted user = %+v", all)
	}
}

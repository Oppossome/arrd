// Package requests keeps who asked for which titles. A title a requester
// asks for is only recorded here, and stays out of the library until it is
// approved, so nothing searches for it.
//
// Several users may ask for the same movie or season; one decision covers
// all of them.
package requests

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"generic-arr-project/internal/library/auth"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/settings"
	"generic-arr-project/internal/store"
	"generic-arr-project/internal/store/db"
)

// Media types.
const (
	Movie = string(settings.MediaMovie)
	TV    = string(settings.MediaTV)
)

// movieSeason is the season number a movie's request is stored under.
const movieSeason = -1

// Status of a request. Only pending, approved and declined are stored; the
// rest follows from the library.
type Status string

const (
	Pending   Status = "pending"
	Approved  Status = "approved"
	Declined  Status = "declined"
	Available Status = "available" // approved and downloaded
)

// Ref names a TMDB title.
type Ref struct {
	MediaType string
	TMDBID    int64
}

// Row is one user's request for a movie or a season.
type Row struct {
	Ref
	ID         int64
	UserID     int64
	Username   string
	Season     int // -1 for a movie
	Status     Status
	Title      string
	Year       int
	PosterPath *string
	CreatedAt  string
}

// Request is a title's requests that share a status.
type Request struct {
	Ref
	Status     Status
	Title      string
	Year       int
	PosterPath *string
	CreatedAt  string // when it was first asked for
	Requesters []string
	Seasons    []Season // TV only, in order
}

// Season is a requested season and who asked for it.
type Season struct {
	Number     int
	Requesters []string
}

// Service records and decides requests.
type Service struct {
	store *store.Store
	media *media.Service
	now   func() time.Time
	// mu keeps a decision and a new request for the same title apart.
	mu sync.Mutex
}

// Deps are the Service's collaborators.
type Deps struct {
	Store *store.Store
	Media *media.Service
	Now   func() time.Time // default time.Now
}

// New creates a Service.
func New(d Deps) (*Service, error) {
	if d.Store == nil || d.Media == nil {
		return nil, errors.New("requests: Store and Media are required")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Service{store: d.Store, media: d.Media, now: d.Now}, nil
}

// Rows lists every user's requests, oldest first. Approved requests for
// titles since removed from the library, or no longer looked for, are left
// out.
func (s *Service) Rows(ctx context.Context) ([]Row, error) {
	stored, err := s.store.ListRequests(ctx)
	if err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	return s.current(ctx, stored)
}

// RowsIn is Rows for a caller that has already read the library.
func (s *Service) RowsIn(ctx context.Context, movies []media.Movie, series []media.Series) ([]Row, error) {
	stored, err := s.store.ListRequests(ctx)
	if err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	return rowsIn(libraryOf(movies, series), stored), nil
}

// current reads the library only if there is something to hold against it.
func (s *Service) current(ctx context.Context, stored []db.ListRequestsRow) ([]Row, error) {
	if len(stored) == 0 {
		return []Row{}, nil
	}
	lib, err := s.loadLibrary(ctx)
	if err != nil {
		return nil, err
	}
	return rowsIn(lib, stored), nil
}

func rowsIn(lib library, stored []db.ListRequestsRow) []Row {
	out := make([]Row, 0, len(stored))
	for _, st := range stored {
		r := st.Request
		row := Row{
			Ref: Ref{r.MediaType, r.TMDBID}, ID: r.ID, UserID: r.UserID, Username: st.Username, Season: int(r.Season),
			Status: Status(r.Status), Title: r.Title, Year: int(r.Year), PosterPath: r.PosterPath, CreatedAt: r.CreatedAt,
		}
		if status, shown := effective(row.Status, lib.state(row.Ref, row.Season)); shown {
			row.Status = status
			out = append(out, row)
		}
	}
	return out
}

// effective is the status a stored request has now; false if it is gone.
func effective(stored Status, st state) (Status, bool) {
	switch {
	case stored == Declined:
		return Declined, true
	case st.available:
		return Available, true
	case st.wanted:
		return Approved, true
	case stored == Approved:
		return "", false
	}
	return Pending, true
}

// List returns the requests viewer may see, newest first: all of them for an
// admin, otherwise only their own.
func (s *Service) List(ctx context.Context, viewer auth.User) ([]Request, error) {
	stored, err := s.store.ListRequests(ctx)
	if err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	if !viewer.IsAdmin() {
		stored = slices.DeleteFunc(stored, func(r db.ListRequestsRow) bool { return r.Request.UserID != viewer.ID })
	}
	rows, err := s.current(ctx, stored)
	if err != nil {
		return nil, err
	}
	return group(rows), nil
}

func group(rows []Row) []Request {
	type key struct {
		ref    Ref
		status Status
	}
	index := map[key]int{}
	out := []Request{}
	for _, r := range rows {
		k := key{r.Ref, r.Status}
		i, found := index[k]
		if !found {
			i = len(out)
			index[k] = i
			out = append(out, Request{
				Ref: r.Ref, Status: r.Status, Title: r.Title, Year: r.Year, PosterPath: r.PosterPath,
				CreatedAt: r.CreatedAt, Requesters: []string{}, Seasons: []Season{},
			})
		}
		req := &out[i]
		req.Requesters = addName(req.Requesters, r.Username)
		if r.MediaType != TV {
			continue
		}
		j := slices.IndexFunc(req.Seasons, func(s Season) bool { return s.Number == r.Season })
		if j < 0 {
			j = len(req.Seasons)
			req.Seasons = append(req.Seasons, Season{Number: r.Season})
		}
		req.Seasons[j].Requesters = addName(req.Seasons[j].Requesters, r.Username)
	}
	for i := range out {
		slices.SortFunc(out[i].Seasons, func(a, b Season) int { return a.Number - b.Number })
	}
	slices.Reverse(out)
	return out
}

func addName(names []string, name string) []string {
	if slices.Contains(names, name) {
		return names
	}
	return append(names, name)
}

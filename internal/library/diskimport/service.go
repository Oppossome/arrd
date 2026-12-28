// Package diskimport adds movies and shows that are already on disk to the
// library: it scans the root folders, matches what it finds to TMDB titles,
// and records the files where they are. It never moves, renames or deletes
// a file.
package diskimport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/settings"
	"generic-arr-project/internal/store"

	"github.com/rs/zerolog"
)

// State is what the service is doing.
type State string

const (
	StateIdle      State = "idle"      // nothing scanned yet, or the scan failed (see Status.Error)
	StateScanning  State = "scanning"  // looking through the folders
	StateReady     State = "ready"     // Status.Items can be imported
	StateImporting State = "importing" // adding the chosen items
	StateDone      State = "done"      // see Status.Imported and Status.Problems
)

// Status is the current or last scan and import. It is kept in memory: a
// restart starts over with StateIdle.
type Status struct {
	State State
	// RootFolderID is the one folder scanned; nil for all of them.
	RootFolderID *int64
	// Done of Total titles have been handled in this scan or import.
	Done, Total int
	// Items are the titles found that the library does not have.
	Items []Item
	// AlreadyInLibrary counts the titles found that it does have.
	AlreadyInLibrary int
	Imported         int
	// Problems are folders that could not be read, or files not imported.
	Problems []Problem
	// Error is why the last scan stopped early.
	Error string
}

// Item is a movie or show found on disk.
type Item struct {
	ID        int
	MediaType settings.MediaType
	// Path is the title's folder, or its file when it has no folder.
	Path     string
	Size     int64
	Quality  string // of a movie's file
	Episodes int    // episodes of a show, by their file names
	// Match is the title it most likely is; nil if there is no guess.
	Match *Match
	// Doubt says why the user should check Match, or why there is none.
	Doubt string
}

// Match is a TMDB title.
type Match struct {
	TMDBID       int64
	Title        string
	Year         int
	PosterPath   string
	BackdropPath string
	LibraryID    *int64 // set if the library lists the title
}

// Problem is something the user should know about a path.
type Problem struct {
	Path    string
	Message string
}

// Pick says which title an item is.
type Pick struct {
	ItemID int
	TMDBID int64
}

// Service scans and imports, one job at a time, in the background.
type Service struct {
	store    *store.Store
	settings *settings.Service
	media    *media.Service
	searcher media.WantedSearcher
	log      *zerolog.Logger
	now      func() time.Time

	ctx  context.Context // cancelled by Stop
	stop context.CancelFunc
	jobs sync.WaitGroup

	mu     sync.Mutex
	status Status
	found  map[int]found // by Item.ID
}

// Deps are the Service's collaborators.
type Deps struct {
	Store    *store.Store
	Settings *settings.Service
	Media    *media.Service
	// Searcher gets the missing episodes of imported shows, if asked to.
	Searcher media.WantedSearcher
	Log      *zerolog.Logger
	Now      func() time.Time
}

// New creates a Service. Call Stop when done with it.
func New(d Deps) (*Service, error) {
	if d.Store == nil || d.Settings == nil || d.Media == nil || d.Searcher == nil || d.Log == nil || d.Now == nil {
		return nil, errors.New("diskimport: Store, Settings, Media, Searcher, Log and Now are required")
	}
	s := &Service{
		store: d.Store, settings: d.Settings, media: d.Media, searcher: d.Searcher, log: d.Log, now: d.Now,
		status: Status{State: StateIdle},
	}
	s.ctx, s.stop = context.WithCancel(context.Background())
	return s, nil
}

// Stop cancels a running job and waits for it to end.
func (s *Service) Stop() {
	s.stop()
	s.jobs.Wait()
}

// Status returns the current or last scan and import.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot()
}

// snapshot copies the status; s.mu must be held.
func (s *Service) snapshot() Status {
	out := s.status
	out.Items = slices.Clone(out.Items)
	out.Problems = slices.Clone(out.Problems)
	return out
}

// Scan starts looking through a root folder, or all of them for nil.
func (s *Service) Scan(ctx context.Context, rootFolderID *int64) (Status, error) {
	roots, err := s.roots(ctx, rootFolderID)
	if err != nil {
		return Status{}, err
	}
	return s.start(Status{State: StateScanning, RootFolderID: rootFolderID}, func(*Status) error { return nil }, func(ctx context.Context) {
		s.scan(ctx, roots)
	})
}

// Import starts adding the picked items to the library. With getMissing,
// the missing episodes of shows new to the library are downloaded too;
// otherwise only their future episodes are.
func (s *Service) Import(picks []Pick, getMissing bool) (Status, error) {
	if len(picks) == 0 {
		return Status{}, apperr.Invalid("items", "choose at least one title")
	}
	var chosen []chosenItem
	check := func(st *Status) error {
		if st.State != StateReady {
			return apperr.Conflict("There is no finished scan to import from.")
		}
		seen := map[int]bool{}
		for _, p := range picks {
			f, ok := s.found[p.ItemID]
			if !ok || seen[p.ItemID] || p.TMDBID <= 0 {
				return apperr.Invalid("items", "item %d is unknown, repeated or has no title", p.ItemID)
			}
			seen[p.ItemID] = true
			chosen = append(chosen, chosenItem{found: f, tmdbID: p.TMDBID})
		}
		return nil
	}
	next := Status{State: StateImporting, Total: len(picks)}
	return s.start(next, check, func(ctx context.Context) { s.importAll(ctx, chosen, getMissing) })
}

// start replaces the status with next and runs job in the background,
// unless a job is running or check refuses.
func (s *Service) start(next Status, check func(*Status) error, job func(context.Context)) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return Status{}, errors.New("arrd is shutting down")
	}
	if s.status.State == StateScanning || s.status.State == StateImporting {
		return Status{}, apperr.Conflict("A scan or import is already running.")
	}
	if err := check(&s.status); err != nil {
		return Status{}, err
	}
	s.status, s.found = next, nil
	s.jobs.Go(func() { job(s.ctx) })
	return s.snapshot(), nil
}

// update changes the status.
func (s *Service) update(change func(*Status)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&s.status)
}

func (s *Service) addProblem(path, format string, args ...any) {
	s.update(func(st *Status) {
		st.Problems = append(st.Problems, Problem{Path: path, Message: fmt.Sprintf(format, args...)})
	})
}

// roots loads one root folder, or every one.
func (s *Service) roots(ctx context.Context, id *int64) ([]settings.RootFolder, error) {
	var all []settings.RootFolder
	for _, mt := range []settings.MediaType{settings.MediaMovie, settings.MediaTV} {
		roots, err := s.settings.RootFolders(ctx, mt)
		if err != nil {
			return nil, err
		}
		all = append(all, roots...)
	}
	if id == nil {
		return all, nil
	}
	for _, r := range all {
		if r.ID == *id {
			return []settings.RootFolder{r}, nil
		}
	}
	return nil, fmt.Errorf("root folder %d: %w", *id, apperr.ErrNotFound)
}

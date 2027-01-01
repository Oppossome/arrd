package requests

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/auth"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/store/db"
)

// Input asks for a movie, or for seasons of a series.
type Input struct {
	Ref
	// Seasons are the wanted season numbers of a series; ignored if
	// AllSeasons.
	Seasons []int
	// AllSeasons asks for every season except specials.
	AllSeasons bool
	// RootFolderID is where an admin wants a new title; nil, and for anyone
	// else, the default folder.
	RootFolderID *int64
}

// titleInfo is what a request keeps to show a title.
type titleInfo struct {
	title      string
	year       int
	posterPath *string
	seasons    []int // TV only: the seasons that may be asked for
}

// Submit records user's request. It is approved at once if the user needs no
// approval or the title is already being looked for; otherwise it waits.
//
// A movie that is downloaded or already requested by this user is a
// conflict; a series with no such season left is media.ErrNothingToRequest.
func (s *Service) Submit(ctx context.Context, user auth.User, in Input) error {
	if err := validate(in); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lib, err := s.loadLibrary(ctx)
	if err != nil {
		return err
	}
	info, err := s.describe(ctx, lib, in.Ref)
	if err != nil {
		return err
	}
	rows, err := s.Rows(ctx)
	if err != nil {
		return err
	}
	record, start := plan(user, in.Ref, wantedSeasons(in, info), lib, rows)
	if len(record)+len(start) == 0 {
		if in.MediaType == TV {
			return media.ErrNothingToRequest
		}
		if lib.state(in.Ref, movieSeason).available {
			return apperr.Conflict("%s is already available", info.title)
		}
		return apperr.Conflict("%s has already been requested", info.title)
	}
	if len(start) > 0 {
		var folder *int64
		if user.IsAdmin() {
			folder = in.RootFolderID
		}
		if err := s.start(ctx, in.Ref, start, folder); err != nil {
			return err
		}
		for _, season := range start {
			record[season] = Approved
		}
	}
	return s.save(ctx, user, in.Ref, info, record)
}

func validate(in Input) error {
	switch {
	case in.MediaType != Movie && in.MediaType != TV:
		return apperr.Invalid("media_type", "must be movie or tv")
	case in.TMDBID <= 0:
		return apperr.Invalid("tmdb_id", "is required")
	case in.MediaType == TV && !in.AllSeasons && len(in.Seasons) == 0:
		return apperr.Invalid("seasons", "is required")
	}
	return nil
}

func wantedSeasons(in Input, info titleInfo) []int {
	if in.MediaType == Movie {
		return []int{movieSeason}
	}
	asked := media.RequestSeriesInput{Seasons: in.Seasons, AllSeasons: in.AllSeasons}
	return slices.DeleteFunc(slices.Clone(info.seasons), func(n int) bool { return !asked.Wants(n) })
}

// plan splits the wanted seasons into those only to record, with their
// status, and those to start looking for.
func plan(user auth.User, ref Ref, seasons []int, lib library, rows []Row) (record map[int]Status, start []int) {
	record = map[int]Status{}
	for _, season := range seasons {
		st := lib.state(ref, season)
		asked := slices.ContainsFunc(rows, func(r Row) bool {
			return r.UserID == user.ID && r.Ref == ref && r.Season == season && r.Status != Declined
		})
		switch {
		case st.available || asked:
		case st.wanted:
			record[season] = Approved
		case user.AutoApproves():
			start = append(start, season)
		default:
			record[season] = Pending
		}
	}
	return record, start
}

func (s *Service) save(ctx context.Context, user auth.User, ref Ref, info titleInfo, seasons map[int]Status) error {
	now := s.now().UTC().Format(auth.TimeLayout)
	return s.store.WithTx(ctx, func(q *db.Queries) error {
		for season, status := range seasons {
			if err := q.UpsertRequest(ctx, db.UpsertRequestParams{
				UserID: user.ID, MediaType: ref.MediaType, TMDBID: ref.TMDBID, Season: int64(season),
				Status: string(status), Title: info.title, Year: int64(info.year), PosterPath: info.posterPath, CreatedAt: now,
			}); err != nil {
				return fmt.Errorf("save request: %w", err)
			}
		}
		return nil
	})
}

// start has arrd look for a movie or seasons of a series, and approves what
// others asked of them.
func (s *Service) start(ctx context.Context, ref Ref, seasons []int, folder *int64) error {
	var err error
	if ref.MediaType == Movie {
		_, err = s.media.RequestMovie(ctx, ref.TMDBID, folder)
	} else {
		_, err = s.media.RequestSeries(ctx, media.RequestSeriesInput{TMDBID: ref.TMDBID, Seasons: seasons, RootFolderID: folder})
		if errors.Is(err, media.ErrNothingToRequest) {
			err = nil
		}
	}
	if err != nil {
		return err
	}
	return s.setPending(ctx, ref, seasons, Approved)
}

func (s *Service) setPending(ctx context.Context, ref Ref, seasons []int, status Status) error {
	if len(seasons) == 0 {
		return nil
	}
	return s.store.WithTx(ctx, func(q *db.Queries) error {
		for _, season := range seasons {
			if err := q.SetPendingRequestStatus(ctx, db.SetPendingRequestStatusParams{
				MediaType: ref.MediaType, TMDBID: ref.TMDBID, Season: int64(season), Status: string(status),
			}); err != nil {
				return fmt.Errorf("update request: %w", err)
			}
		}
		return nil
	})
}

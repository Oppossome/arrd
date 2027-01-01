package requests

import (
	"context"
	"fmt"
	"slices"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/store/db"
)

// Approve approves a title's pending requests and has arrd look for it. For a
// series, seasons limits the approval and the other pending seasons are
// declined; nil approves them all.
func (s *Service) Approve(ctx context.Context, ref Ref, seasons []int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, err := s.pendingSeasons(ctx, ref)
	if err != nil {
		return err
	}
	approved := pending
	var declined []int
	if ref.MediaType == TV && seasons != nil {
		approved, declined = nil, nil
		for _, n := range pending {
			if slices.Contains(seasons, n) {
				approved = append(approved, n)
			} else {
				declined = append(declined, n)
			}
		}
		if len(approved) == 0 {
			return apperr.Invalid("seasons", "has none of the pending seasons")
		}
	}
	if err := s.start(ctx, ref, approved, nil); err != nil {
		return err
	}
	return s.setPending(ctx, ref, declined, Declined)
}

// Decline declines a title's pending requests.
func (s *Service) Decline(ctx context.Context, ref Ref) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, err := s.pendingSeasons(ctx, ref)
	if err != nil {
		return err
	}
	return s.setPending(ctx, ref, pending, Declined)
}

// Cancel withdraws user's own pending requests for a title.
func (s *Service) Cancel(ctx context.Context, userID int64, ref Ref) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.Rows(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(rows, func(r Row) bool { return r.UserID == userID && r.Ref == ref && r.Status == Pending }) {
		return fmt.Errorf("pending request: %w", apperr.ErrNotFound)
	}
	if _, err := s.store.DeletePendingRequests(ctx, db.DeletePendingRequestsParams{
		UserID: userID, MediaType: ref.MediaType, TMDBID: ref.TMDBID,
	}); err != nil {
		return fmt.Errorf("cancel request: %w", err)
	}
	return nil
}

// pendingSeasons are the seasons of a title that wait for a decision.
func (s *Service) pendingSeasons(ctx context.Context, ref Ref) ([]int, error) {
	rows, err := s.Rows(ctx)
	if err != nil {
		return nil, err
	}
	var out []int
	for _, r := range rows {
		if r.Ref == ref && r.Status == Pending && !slices.Contains(out, r.Season) {
			out = append(out, r.Season)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("pending request: %w", apperr.ErrNotFound)
	}
	slices.Sort(out)
	return out, nil
}

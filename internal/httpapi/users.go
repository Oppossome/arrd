package httpapi

import (
	"context"
	"errors"

	"generic-arr-project/internal/httpapi/apigen"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/auth"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/requests"
)

func (h *handlers) ListUsers(ctx context.Context, _ apigen.ListUsersRequestObject) (apigen.ListUsersResponseObject, error) {
	out, err := h.svc.Auth.Users(ctx)
	if err != nil {
		return nil, err
	}
	return apigen.ListUsers200JSONResponse(mapSlice(out, toAPIUser)), nil
}

func (h *handlers) CreateUser(ctx context.Context, req apigen.CreateUserRequestObject) (apigen.CreateUserResponseObject, error) {
	out, err := h.svc.Auth.CreateUser(ctx, auth.NewUser{
		Username: req.Body.Username, Password: req.Body.Password,
		Role: auth.Role(req.Body.Role), AutoApprove: deref(req.Body.AutoApprove),
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateUser201JSONResponse(toAPIUser(out)), nil
}

func (h *handlers) UpdateUser(ctx context.Context, req apigen.UpdateUserRequestObject) (apigen.UpdateUserResponseObject, error) {
	out, err := h.svc.Auth.UpdateUser(ctx, req.ID,
		auth.UserUpdate{Password: req.Body.Password, AutoApprove: req.Body.AutoApprove}, sessionCookie(httpRequest(ctx)))
	if err != nil {
		return nil, err
	}
	return apigen.UpdateUser200JSONResponse(toAPIUser(out)), nil
}

func (h *handlers) DeleteUser(ctx context.Context, req apigen.DeleteUserRequestObject) (apigen.DeleteUserResponseObject, error) {
	if err := h.svc.Auth.DeleteUser(ctx, req.ID); err != nil {
		return nil, err
	}
	return apigen.DeleteUser204Response{}, nil
}

func (h *handlers) ListRequests(ctx context.Context, _ apigen.ListRequestsRequestObject) (apigen.ListRequestsResponseObject, error) {
	out, err := h.svc.Requests.List(ctx, currentUser(ctx))
	if err != nil {
		return nil, err
	}
	return apigen.ListRequests200JSONResponse(mapSlice(out, toAPIRequest)), nil
}

func (h *handlers) CreateRequest(ctx context.Context, req apigen.CreateRequestRequestObject) (apigen.CreateRequestResponseObject, error) {
	err := h.svc.Requests.Submit(ctx, currentUser(ctx), requests.Input{
		Ref:     requests.Ref{MediaType: string(req.Body.MediaType), TMDBID: req.Body.TMDBID},
		Seasons: derefSlice(req.Body.Seasons), AllSeasons: deref(req.Body.AllSeasons),
	})
	if errors.Is(err, media.ErrNothingToRequest) {
		return nil, apperr.Conflict("those seasons have already been requested")
	}
	if err != nil {
		return nil, err
	}
	return apigen.CreateRequest204Response{}, nil
}

func (h *handlers) CancelRequest(ctx context.Context, req apigen.CancelRequestRequestObject) (apigen.CancelRequestResponseObject, error) {
	ref := requests.Ref{MediaType: string(req.MediaType), TMDBID: req.TMDBID}
	if err := h.svc.Requests.Cancel(ctx, currentUser(ctx).ID, ref); err != nil {
		return nil, err
	}
	return apigen.CancelRequest204Response{}, nil
}

func (h *handlers) ApproveRequest(ctx context.Context, req apigen.ApproveRequestRequestObject) (apigen.ApproveRequestResponseObject, error) {
	ref := requests.Ref{MediaType: string(req.MediaType), TMDBID: req.TMDBID}
	if err := h.svc.Requests.Approve(ctx, ref, derefSlice(req.Body.Seasons)); err != nil {
		return nil, err
	}
	return apigen.ApproveRequest204Response{}, nil
}

func (h *handlers) DeclineRequest(ctx context.Context, req apigen.DeclineRequestRequestObject) (apigen.DeclineRequestResponseObject, error) {
	ref := requests.Ref{MediaType: string(req.MediaType), TMDBID: req.TMDBID}
	if err := h.svc.Requests.Decline(ctx, ref); err != nil {
		return nil, err
	}
	return apigen.DeclineRequest204Response{}, nil
}

func toAPIUser(u auth.User) apigen.User {
	return apigen.User{ID: u.ID, Username: u.Username, Role: apigen.Role(u.Role), AutoApprove: u.AutoApprove, CreatedAt: u.CreatedAt}
}

func toAPIRequest(r requests.Request) apigen.TitleRequest {
	return apigen.TitleRequest{
		MediaType: apigen.MediaType(r.MediaType), TMDBID: r.TMDBID, Status: apigen.RequestStatus(r.Status),
		Title: r.Title, Year: r.Year, PosterPath: r.PosterPath, CreatedAt: r.CreatedAt, Requesters: r.Requesters,
		Seasons: mapSlice(r.Seasons, func(s requests.Season) apigen.RequestSeason {
			return apigen.RequestSeason{Season: s.Number, Requesters: s.Requesters}
		}),
	}
}

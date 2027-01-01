package seerr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"generic-arr-project/internal/library/auth"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/requests"
	"generic-arr-project/internal/library/settings"
)

func (h *handlers) routeRequests(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/request", h.serve(h.listRequests))
	mux.HandleFunc("POST /api/v1/request", h.serve(h.createRequest))
	mux.HandleFunc("GET /api/v1/request/count", h.serve(h.countRequests))
	mux.HandleFunc("GET /api/v1/request/{id}", h.serve(h.getRequest))
	mux.HandleFunc("PUT /api/v1/request/{id}", h.adminOnly(h.updateRequest))
	mux.HandleFunc("DELETE /api/v1/request/{id}", h.serve(h.deleteRequest))
	mux.HandleFunc("POST /api/v1/request/{id}/approve", h.adminOnly(h.approveRequest))
	mux.HandleFunc("POST /api/v1/request/{id}/decline", h.adminOnly(h.declineRequest))
	mux.HandleFunc("POST /api/v1/request/{id}/retry", h.adminOnly(h.retryRequest))

	mux.HandleFunc("GET /api/v1/media", h.serve(h.listMedia))
	mux.HandleFunc("DELETE /api/v1/media/{id}", h.adminOnly(h.deleteMedia))

	mux.HandleFunc("GET /api/v1/issue", h.serve(func(r *http.Request) (response, error) {
		p, err := paginate(r, []any{}, 10)
		return response{body: p}, err
	}))
	mux.HandleFunc("GET /api/v1/issue/count", h.fixed(map[string]int{
		"total": 0, "video": 0, "audio": 0, "subtitles": 0, "others": 0, "open": 0, "closed": 0,
	}))
}

// matchesFilter reports whether q is listed under one of Seerr's request
// filters. arrd has no failed or deleted requests.
func matchesFilter(q request, filter string) bool {
	switch filter {
	case "", "all":
		return true
	case "pending":
		return q.status == requestPending
	case "approved":
		return q.status == requestApproved
	case "processing", "unavailable":
		return q.status == requestApproved && q.title.status != mediaAvailable
	case "completed":
		return q.status == requestCompleted
	case "available":
		return q.status == requestCompleted && q.title.status == mediaAvailable
	}
	return false
}

func (h *handlers) listRequests(r *http.Request) (response, error) {
	by := r.URL.Query().Get("requestedBy")
	if by == "" {
		return h.requestsBy(r, 0)
	}
	id, err := strconv.ParseInt(by, 10, 64)
	if err != nil || id <= 0 {
		return response{}, fail(http.StatusBadRequest, "requestedBy must be a user id")
	}
	return h.requestsBy(r, id)
}

// requestsBy lists the requests that count for a user; 0 for everyone's.
func (h *handlers) requestsBy(r *http.Request, by int64) (response, error) {
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	q := r.URL.Query()
	kind := q.Get("mediaType")
	matching := []request{}
	for _, req := range c.requests {
		if !matchesFilter(req, q.Get("filter")) ||
			(kind != "" && kind != "all" && kind != req.title.key.kind) ||
			(by != 0 && !slices.Contains(req.requesters, by)) {
			continue
		}
		matching = append(matching, req)
	}
	if q.Get("sortDirection") == "asc" {
		slices.Reverse(matching)
	}
	p, err := paginate(r, matching, 10)
	if err != nil {
		return response{}, err
	}
	return ok(convertPage(p, func(req request) requestJSON { return c.requestJSON(req, req.title.mediaJSON()) }))
}

func (h *handlers) countRequests(r *http.Request) (response, error) {
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	n := map[string]int{
		"total": 0, "movie": 0, "tv": 0, "pending": 0, "approved": 0, "declined": 0,
		"processing": 0, "available": 0, "completed": 0,
	}
	for _, req := range c.requests {
		n["total"]++
		n[req.title.key.kind]++
		switch req.status {
		case requestCompleted:
			// Overseerr's clients read "available", Seerr's "completed".
			n["completed"]++
			n["available"]++
		case requestPending:
			n["pending"]++
		case requestDeclined:
			n["declined"]++
		default:
			n["approved"]++
			n["processing"]++
		}
	}
	return ok(n)
}

// seasonList is a list of season numbers, or "all".
type seasonList struct {
	all     bool
	numbers []int
}

func (l *seasonList) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, []byte(`"all"`)) {
		l.all = true
		return nil
	}
	return json.Unmarshal(b, &l.numbers)
}

func (h *handlers) createRequest(r *http.Request) (response, error) {
	var body struct {
		MediaType  string     `json:"mediaType"`
		MediaID    int64      `json:"mediaId"`
		Seasons    seasonList `json:"seasons"`
		Is4K       bool       `json:"is4k"`
		RootFolder string     `json:"rootFolder"`
		UserID     *int64     `json:"userId"`
	}
	if err := decodeBody(r, &body); err != nil {
		return response{}, err
	}
	switch {
	case body.MediaType != typeMovie && body.MediaType != typeTV:
		return response{}, fail(http.StatusBadRequest, "mediaType must be movie or tv")
	case body.MediaID <= 0:
		return response{}, fail(http.StatusBadRequest, "mediaId is required")
	case body.Is4K:
		return response{}, fail(http.StatusForbidden, "arrd has no separate 4K library.")
	}

	ctx := r.Context()
	user, err := h.requestingUser(ctx, body.UserID)
	if err != nil {
		return response{}, err
	}
	// Only an admin chooses folders.
	var folder *int64
	if currentUser(ctx).IsAdmin() {
		if folder, err = h.rootFolderID(ctx, settings.MediaType(body.MediaType), body.RootFolder); err != nil {
			return response{}, err
		}
	}
	ref := requests.Ref{MediaType: body.MediaType, TMDBID: body.MediaID}
	err = h.svc.Requests.Submit(ctx, user, requests.Input{
		Ref: ref, RootFolderID: folder, Seasons: body.Seasons.numbers, AllSeasons: body.Seasons.all,
	})
	if errors.Is(err, media.ErrNothingToRequest) {
		return response{}, fail(http.StatusAccepted, "No seasons available to request")
	}
	if err != nil {
		return response{}, err
	}

	c, err := h.catalogFor(ctx, user)
	if err != nil {
		return response{}, err
	}
	// A request that waits comes before the library's, which may also count
	// for this user.
	var created *request
	for _, req := range c.requests {
		if req.title.key == keyOf(ref) && slices.Contains(req.requesters, user.ID) && req.status != requestDeclined &&
			(created == nil || req.status == requestPending) {
			created = &req
		}
	}
	if created == nil {
		return response{}, fail(http.StatusNotFound, "The title was removed while it was being requested.")
	}
	return response{status: http.StatusCreated, body: c.requestJSON(*created, created.title.mediaJSON())}, nil
}

// requestingUser is whom a request is for: the caller, or for an admin
// whoever they name.
func (h *handlers) requestingUser(ctx context.Context, id *int64) (auth.User, error) {
	viewer := currentUser(ctx)
	if id == nil || *id == viewer.ID {
		return viewer, nil
	}
	if !viewer.IsAdmin() {
		return auth.User{}, fail(http.StatusForbidden, forbiddenMessage)
	}
	return h.userByID(ctx, *id)
}

// rootFolderID finds the root folder a client picked by its path; nil if it
// picked none.
func (h *handlers) rootFolderID(ctx context.Context, mt settings.MediaType, path string) (*int64, error) {
	if path == "" {
		return nil, nil
	}
	folders, err := h.svc.Settings.RootFolders(ctx, mt)
	if err != nil {
		return nil, err
	}
	for _, f := range folders {
		if f.Path == path {
			return &f.ID, nil
		}
	}
	return nil, fail(http.StatusBadRequest, "rootFolder %q is not one of arrd's folders", path)
}

// requestByID finds one of the requests the caller may see.
func (h *handlers) requestByID(r *http.Request) (*catalog, request, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, request{}, err
	}
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return nil, request{}, err
	}
	for _, req := range c.requests {
		if req.id == id {
			return c, req, nil
		}
	}
	return nil, request{}, fail(http.StatusNotFound, "Request not found.")
}

func (h *handlers) titleByID(r *http.Request, notFound string, known func(title) bool) (title, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return title{}, err
	}
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return title{}, err
	}
	for _, t := range c.titles {
		if t.id == id && known(t) {
			return t, nil
		}
	}
	return title{}, fail(http.StatusNotFound, "%s", notFound)
}

func answer(c *catalog, req request) (response, error) {
	return ok(c.requestJSON(req, req.title.mediaJSON()))
}

func (h *handlers) getRequest(r *http.Request) (response, error) {
	c, req, err := h.requestByID(r)
	if err != nil {
		return response{}, err
	}
	return answer(c, req)
}

func (h *handlers) updateRequest(r *http.Request) (response, error) {
	_, req, err := h.requestByID(r)
	if err != nil {
		return response{}, err
	}
	if req.status == requestPending {
		return response{}, fail(http.StatusConflict, "arrd cannot edit requests; approve seasons in its web UI.")
	}
	return response{}, fail(http.StatusConflict, "Only pending requests can be modified.")
}

func refOf(t *title) requests.Ref { return requests.Ref{MediaType: t.key.kind, TMDBID: t.key.tmdbID} }

// approveRequest approves everything pending for the request's title. An
// approved request stays as it is.
func (h *handlers) approveRequest(r *http.Request) (response, error) {
	c, req, err := h.requestByID(r)
	if err != nil {
		return response{}, err
	}
	if req.status == requestPending {
		if err := h.svc.Requests.Approve(r.Context(), refOf(req.title), nil); err != nil {
			return response{}, err
		}
		req.setStatus(requestApproved)
	}
	return answer(c, req)
}

// unmonitor stops arrd from looking for t.
func (h *handlers) unmonitor(ctx context.Context, t title) error {
	monitored := false
	var err error
	if t.key.kind == typeMovie {
		_, err = h.svc.Media.UpdateMovie(ctx, t.libraryID, media.UpdateMovieInput{Monitored: &monitored})
	} else {
		_, err = h.svc.Media.UpdateSeries(ctx, t.libraryID, media.UpdateSeriesInput{Monitored: &monitored})
	}
	return err
}

// deleteRequest withdraws a pending request, or for an admin stops looking
// for an approved one's title. Requesters cannot take back what is approved.
func (h *handlers) deleteRequest(r *http.Request) (response, error) {
	_, req, err := h.requestByID(r)
	if err != nil {
		return response{}, err
	}
	deleted := response{status: http.StatusNoContent}
	switch {
	case req.status == requestPending:
		return deleted, h.svc.Requests.Cancel(r.Context(), req.by.id, refOf(req.title))
	case !currentUser(r.Context()).IsAdmin():
		return response{}, fail(http.StatusForbidden, forbiddenMessage)
	case req.status == requestDeclined:
		return response{}, fail(http.StatusConflict, "A declined request cannot be removed.")
	}
	return deleted, h.unmonitor(r.Context(), *req.title)
}

func (h *handlers) declineRequest(r *http.Request) (response, error) {
	c, req, err := h.requestByID(r)
	if err != nil {
		return response{}, err
	}
	switch req.status {
	case requestPending:
		err = h.svc.Requests.Decline(r.Context(), refOf(req.title))
	case requestDeclined:
	default:
		err = h.unmonitor(r.Context(), *req.title)
	}
	if err != nil {
		return response{}, err
	}
	req.setStatus(requestDeclined)
	return answer(c, req)
}

func (h *handlers) retryRequest(r *http.Request) (response, error) {
	c, req, err := h.requestByID(r)
	if err != nil {
		return response{}, err
	}
	t := req.title
	switch {
	case req.status != requestApproved && req.status != requestCompleted:
		return response{}, fail(http.StatusConflict, "Only approved requests can be retried.")
	case t.key.kind == typeTV:
		h.svc.Media.RetrySeries(r.Context(), t.libraryID)
	default:
		if err := h.svc.Media.RetryMovie(r.Context(), t.libraryID); err != nil {
			return response{}, err
		}
	}
	return answer(c, req)
}

func (h *handlers) listMedia(r *http.Request) (response, error) {
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	filter, added := r.URL.Query().Get("filter"), r.URL.Query().Get("sort") == "mediaAdded"
	matching := []title{}
	for _, t := range c.media() {
		if (added && !t.hasFiles()) || !matchesMediaFilter(t, filter) {
			continue
		}
		matching = append(matching, t)
	}
	p, err := paginate(r, matching, 20)
	if err != nil {
		return response{}, err
	}
	return ok(convertPage(p, title.mediaJSON))
}

func matchesMediaFilter(t title, filter string) bool {
	switch filter {
	case "available":
		return t.status == mediaAvailable
	case "partial":
		return t.status == mediaPartiallyAvailable
	case "allavailable":
		return t.hasFiles()
	case "processing":
		return t.status == mediaProcessing
	case "pending":
		return t.status == mediaPending
	}
	return true
}

// deleteMedia makes Seerr forget a title along with its request. arrd keeps
// the title and its files, and only stops looking for it.
func (h *handlers) deleteMedia(r *http.Request) (response, error) {
	t, err := h.titleByID(r, "Media not found.", title.known)
	if err != nil {
		return response{}, err
	}
	if t.libraryID == 0 {
		return response{status: http.StatusNoContent}, h.svc.Requests.Decline(r.Context(), refOf(&t))
	}
	return response{status: http.StatusNoContent}, h.unmonitor(r.Context(), t)
}

package seerr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/settings"
)

func (h *handlers) routeRequests(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/request", h.serve(h.listRequests))
	mux.HandleFunc("POST /api/v1/request", h.serve(h.createRequest))
	mux.HandleFunc("GET /api/v1/request/count", h.serve(h.countRequests))
	mux.HandleFunc("GET /api/v1/request/{id}", h.serve(h.getRequest))
	mux.HandleFunc("PUT /api/v1/request/{id}", h.serve(func(r *http.Request) (response, error) {
		if _, err := h.requestByID(r); err != nil {
			return response{}, err
		}
		return response{}, fail(http.StatusConflict, "Only pending requests can be modified.")
	}))
	mux.HandleFunc("DELETE /api/v1/request/{id}", h.serve(h.deleteRequest))
	// Every request is already approved.
	mux.HandleFunc("POST /api/v1/request/{id}/approve", h.serve(h.getRequest))
	mux.HandleFunc("POST /api/v1/request/{id}/decline", h.serve(h.declineRequest))
	mux.HandleFunc("POST /api/v1/request/{id}/retry", h.serve(h.retryRequest))

	mux.HandleFunc("GET /api/v1/media", h.serve(h.listMedia))
	mux.HandleFunc("DELETE /api/v1/media/{id}", h.serve(h.deleteMedia))

	mux.HandleFunc("GET /api/v1/issue", h.serve(func(r *http.Request) (response, error) {
		p, err := paginate(r, []any{}, 10)
		return response{body: p}, err
	}))
	mux.HandleFunc("GET /api/v1/issue/count", h.fixed(map[string]int{
		"total": 0, "video": 0, "audio": 0, "subtitles": 0, "others": 0, "open": 0, "closed": 0,
	}))
}

// matchesFilter reports whether t is listed under one of Seerr's request
// filters. arrd has no pending, failed or deleted requests.
func matchesFilter(t title, filter string) bool {
	switch filter {
	case "", "all":
		return true
	case "approved":
		return t.requestStatus() == requestApproved
	case "processing", "unavailable":
		return t.requestStatus() == requestApproved && t.status != mediaAvailable
	case "completed":
		return t.requestStatus() == requestCompleted
	case "available":
		return t.requestStatus() == requestCompleted && t.status == mediaAvailable
	}
	return false
}

func (h *handlers) listRequests(r *http.Request) (response, error) {
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	q := r.URL.Query()
	kind, by := q.Get("mediaType"), q.Get("requestedBy")
	matching := []title{}
	for _, t := range c.requests() {
		if !matchesFilter(t, q.Get("filter")) ||
			(kind != "" && kind != "all" && kind != t.key.kind) ||
			(by != "" && by != adminIDText) {
			continue
		}
		matching = append(matching, t)
	}
	if q.Get("sortDirection") == "asc" {
		slices.Reverse(matching)
	}
	p, err := paginate(r, matching, 10)
	if err != nil {
		return response{}, err
	}
	return ok(convertPage(p, func(t title) requestJSON { return t.requestJSON(t.mediaJSON()) }))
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
	for _, t := range c.requests() {
		n["total"]++
		n[t.key.kind]++
		if t.requestStatus() == requestCompleted {
			// Overseerr's clients read "available", Seerr's "completed".
			n["completed"]++
			n["available"]++
			continue
		}
		n["approved"]++
		n["processing"]++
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
		UserID     *int       `json:"userId"`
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
	case body.UserID != nil && *body.UserID != adminID:
		return response{}, fail(http.StatusNotFound, "User not found.")
	}

	ctx := r.Context()
	folder, err := h.rootFolderID(ctx, settings.MediaType(body.MediaType), body.RootFolder)
	if err != nil {
		return response{}, err
	}
	if body.MediaType == typeMovie {
		if _, err := h.svc.Media.RequestMovie(ctx, body.MediaID, folder); err != nil {
			return response{}, err
		}
	} else {
		_, err := h.svc.Media.RequestSeries(ctx, media.RequestSeriesInput{
			TMDBID: body.MediaID, RootFolderID: folder, Seasons: body.Seasons.numbers, AllSeasons: body.Seasons.all,
		})
		if errors.Is(err, media.ErrNothingToRequest) {
			return response{}, fail(http.StatusAccepted, "No seasons available to request")
		}
		if err != nil {
			return response{}, err
		}
	}

	c, err := h.loadCatalog(ctx)
	if err != nil {
		return response{}, err
	}
	t := c.byKey[titleKey{body.MediaType, body.MediaID}]
	if t == nil {
		return response{}, fail(http.StatusNotFound, "The title was removed while it was being requested.")
	}
	return response{status: http.StatusCreated, body: t.requestJSON(t.mediaJSON())}, nil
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

func (h *handlers) requestByID(r *http.Request) (title, error) {
	return h.titleByID(r, "Request not found.", func(t title) bool { return t.requested })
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

func (h *handlers) getRequest(r *http.Request) (response, error) {
	t, err := h.requestByID(r)
	if err != nil {
		return response{}, err
	}
	return ok(t.requestJSON(t.mediaJSON()))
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

func (h *handlers) deleteRequest(r *http.Request) (response, error) {
	t, err := h.requestByID(r)
	if err != nil {
		return response{}, err
	}
	return response{status: http.StatusNoContent}, h.unmonitor(r.Context(), t)
}

func (h *handlers) declineRequest(r *http.Request) (response, error) {
	t, err := h.requestByID(r)
	if err != nil {
		return response{}, err
	}
	if err := h.unmonitor(r.Context(), t); err != nil {
		return response{}, err
	}
	out := t.requestJSON(t.mediaJSON())
	out.Status = requestDeclined
	return ok(out)
}

func (h *handlers) retryRequest(r *http.Request) (response, error) {
	t, err := h.requestByID(r)
	if err != nil {
		return response{}, err
	}
	if t.key.kind == typeTV {
		h.svc.Media.RetrySeries(r.Context(), t.libraryID)
	} else if err := h.svc.Media.RetryMovie(r.Context(), t.libraryID); err != nil {
		return response{}, err
	}
	return ok(t.requestJSON(t.mediaJSON()))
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
		return false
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
	return response{status: http.StatusNoContent}, h.unmonitor(r.Context(), t)
}

// Package seerr serves the part of the Seerr API (also Overseerr's and
// Jellyseerr's) that apps built for it use, so that they can search, request
// and follow titles in arrd. The API is Seerr's, described by its
// seerr-api.yml, and not part of tools/openapi.yaml.
//
// Seerr's users are arrd's, and requests match up with arrd's like this:
//
//   - The API key acts as the first admin, or as the user in X-Api-User.
//   - A monitored title is an approved request, and a completed one once it is
//     downloaded. It is credited to those who asked for it, else the admin.
//     Declining or deleting it unmonitors; files and running downloads are
//     left alone.
//   - An approved request has the same id as its title. Pending and declined
//     requests are one per user, with ids from ticketIDBase.
//   - There is one Radarr and one Sonarr server, both arrd itself, and no 4K.
package seerr

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"generic-arr-project/internal/library"
	"generic-arr-project/internal/library/apperr"

	"github.com/rs/zerolog"
)

const maxBodySize = 1 << 20

type handlers struct {
	svc *library.Services
	log *zerolog.Logger
}

// New returns the handler for Seerr's paths, which start with /api/v1/.
func New(svc *library.Services, log *zerolog.Logger) (http.Handler, error) {
	if svc == nil || log == nil {
		return nil, errors.New("seerr: service and log are required")
	}
	logger := log.With().Str("component", "seerr").Logger()
	h := &handlers{svc: svc, log: &logger}

	authed := http.NewServeMux()
	h.routeAccount(authed)
	h.routeRequests(authed)
	h.routeTitles(authed)
	h.routeDiscover(authed)
	authed.HandleFunc("/", h.unsupported)

	root := http.NewServeMux()
	h.routePublic(root)
	root.Handle("/", h.requireUser(authed))
	return h.requireSetup(trimTrailingSlash(root)), nil
}

// trimTrailingSlash accepts "/api/v1/search/" for "/api/v1/search", as
// Seerr does; Requestrr relies on it.
func trimTrailingSlash(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if trimmed := strings.TrimRight(r.URL.Path, "/"); trimmed != "" && trimmed != r.URL.Path {
			r = r.Clone(r.Context())
			r.URL.Path, r.URL.RawPath = trimmed, ""
		}
		next.ServeHTTP(w, r)
	})
}

// response is what an endpoint answers with; the zero status means 200.
type response struct {
	status int
	body   any
}

func ok(body any) (response, error) { return response{body: body}, nil }

// endpoint handles one route.
type endpoint func(r *http.Request) (response, error)

func (h *handlers) serve(e endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
		res, err := e(r)
		if err != nil {
			h.writeErr(w, r, err)
			return
		}
		if res.status == http.StatusNoContent {
			w.WriteHeader(res.status)
			return
		}
		if res.status == 0 {
			res.status = http.StatusOK
		}
		writeJSON(w, res.status, res.body)
	}
}

// fixed answers every request with the same body.
func (h *handlers) fixed(body any) http.HandlerFunc {
	return h.serve(func(*http.Request) (response, error) { return ok(body) })
}

func (h *handlers) unsupported(w http.ResponseWriter, r *http.Request) {
	h.log.Debug().Str("method", r.Method).Str("path", r.URL.Path).Msg("unsupported seerr endpoint")
	writeJSON(w, http.StatusNotFound, errorBody{Message: "arrd does not support this Seerr endpoint"})
}

type errorBody struct {
	// Status is set where Seerr's clients look for it in the body.
	Status  int    `json:"status,omitempty"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
}

// statusError is an error with the status and message Seerr reports.
type statusError struct {
	status  int
	message string
}

func (e *statusError) Error() string { return e.message }

func fail(status int, format string, args ...any) error {
	return &statusError{status: status, message: fmt.Sprintf(format, args...)}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeErr reports err as Seerr would. Unexpected errors are logged.
func (h *handlers) writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var se *statusError
	var ve *apperr.ValidationError
	var ce *apperr.ConflictError
	var rl *apperr.RateLimitedError
	status := http.StatusInternalServerError
	switch {
	case errors.As(err, &se):
		status = se.status
	case errors.As(err, &ve):
		status = http.StatusBadRequest
	case errors.As(err, &ce):
		status = http.StatusConflict
	case errors.As(err, &rl):
		status = http.StatusTooManyRequests
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(rl.RetryAfter.Seconds()))))
	case errors.Is(err, apperr.ErrNotFound):
		status = http.StatusNotFound
	case r.Context().Err() != nil:
		h.log.Debug().Str("method", r.Method).Str("path", r.URL.Path).Err(err).Msg("request canceled")
	default:
		h.log.Error().Str("method", r.Method).Str("path", r.URL.Path).Err(err).Msg("request failed")
	}
	writeJSON(w, status, errorBody{Status: status, Message: err.Error()})
}

func decodeBody(r *http.Request, out any) error {
	if err := json.NewDecoder(r.Body).Decode(out); err != nil {
		return fail(http.StatusBadRequest, "invalid request body: %v", err)
	}
	return nil
}

// pathID is a positive number in the request path.
func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, fail(http.StatusNotFound, "%q is not an id", r.PathValue(name))
	}
	return id, nil
}

// queryInt is a number of at least minimum in the query, or fallback if absent.
func queryInt(r *http.Request, name string, minimum, fallback int) (int, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minimum {
		return 0, fail(http.StatusBadRequest, "%s must be a number of at least %d", name, minimum)
	}
	return n, nil
}

type pageInfo struct {
	Pages    int `json:"pages"`
	PageSize int `json:"pageSize"`
	Results  int `json:"results"`
	Page     int `json:"page"`
}

// page is Seerr's envelope for lists that are read with take and skip.
type page[T any] struct {
	PageInfo pageInfo `json:"pageInfo"`
	Results  []T      `json:"results"`
}

// convertPage converts the results of p.
func convertPage[T, R any](p page[T], convert func(T) R) page[R] {
	out := page[R]{PageInfo: p.PageInfo, Results: make([]R, len(p.Results))}
	for i, item := range p.Results {
		out.Results[i] = convert(item)
	}
	return out
}

func paginate[T any](r *http.Request, all []T, defaultSize int) (page[T], error) {
	size, err := queryInt(r, "take", 0, defaultSize)
	if err != nil {
		return page[T]{}, err
	}
	if size == 0 {
		size = defaultSize
	}
	skip, err := queryInt(r, "skip", 0, 0)
	if err != nil {
		return page[T]{}, err
	}
	total := len(all)
	start := min(skip, total)
	count := min(size, total-start)
	pages := total / size
	if total%size != 0 {
		pages++
	}
	return page[T]{
		PageInfo: pageInfo{Pages: pages, PageSize: size, Results: total, Page: skip/size + 1},
		Results:  append([]T{}, all[start:start+count]...),
	}, nil
}

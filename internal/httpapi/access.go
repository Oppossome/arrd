package httpapi

import (
	"context"
	"net/http"
	"path/filepath"

	"generic-arr-project/internal/library/auth"
)

const forbiddenMessage = "only an admin can do this"

// requesterRoutes is everything a user who is not an admin may call, besides
// the public operations. Anything not listed is for admins.
var requesterRoutes = []string{
	"GET /api/v1/posters/{size}/{file}",
	"GET /api/v1/discover/",
	"GET /api/v1/movies",
	"GET /api/v1/movies/lookup",
	"GET /api/v1/movies/{id}",
	"GET /api/v1/series",
	"GET /api/v1/series/lookup",
	"GET /api/v1/series/{id}",
	"GET /api/v1/series/{id}/episodes",
	"GET /api/v1/requests",
	"POST /api/v1/requests",
	"DELETE /api/v1/requests/{mediaType}/{tmdbId}",
	"PUT /api/v1/settings/password",
}

// limitByRole refuses requesters the operations that are for admins.
func limitByRole(next http.Handler) http.Handler {
	open := http.NewServeMux()
	for _, route := range requesterRoutes {
		open.Handle(route, next)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFrom(r.Context())
		if ok && user.IsAdmin() {
			next.ServeHTTP(w, r)
			return
		}
		if _, pattern := open.Handler(r); !ok || pattern == "" {
			writeJSON(w, http.StatusForbidden, errorBody{Error: forbiddenMessage})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// actAs returns r acting as user.
func actAs(r *http.Request, user auth.User) *http.Request {
	return r.WithContext(auth.WithUser(r.Context(), user))
}

// currentUser is who the guards let through.
func currentUser(ctx context.Context) auth.User {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		panic("httpapi: no user in context; is the route behind requireAuth?")
	}
	return user
}

// shownPath is a library file's path as the caller may see it: requesters
// are not told about folders.
func shownPath(ctx context.Context, path *string) *string {
	if path == nil || currentUser(ctx).IsAdmin() {
		return path
	}
	name := filepath.Base(*path)
	return &name
}

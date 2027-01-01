package seerr

import (
	"context"
	"errors"
	"net/http"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/auth"
	"generic-arr-project/internal/library/settings"
)

const (
	// apiVersion is the Seerr release whose API this follows. Clients check
	// it against the oldest version they support.
	apiVersion = "3.0.0"

	// permissionAdmin implies every other permission.
	permissionAdmin       = 2
	permissionRequest     = 32
	permissionAutoApprove = 128
	userTypeLocal         = 2
	// userCreatedAt stands in for a date clients do not need.
	userCreatedAt = "1970-01-01T00:00:00Z"

	mediaServerNotConfigured = 4

	// serverID and profileID name arrd as the only Radarr and Sonarr server,
	// with its quality settings as the only profile.
	serverID   = 0
	profileID  = 1
	serverName = "arrd"
)

func (h *handlers) routePublic(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/status", h.fixed(map[string]any{
		"version": apiVersion, "commitTag": "arrd", "updateAvailable": false, "commitsBehind": 0, "restartRequired": false,
	}))
	mux.HandleFunc("GET /api/v1/settings/public", h.fixed(publicSettings()))
	mux.HandleFunc("POST /api/v1/auth/local", h.login)
	mux.HandleFunc("POST /api/v1/auth/jellyfin", h.login)
	mux.HandleFunc("POST /api/v1/auth/logout", h.logout)
}

func (h *handlers) routeAccount(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/auth/me", h.serve(h.me))
	mux.HandleFunc("GET /api/v1/user", h.serve(h.users))
	// Clients that hold the API key look up the account of a Jellyfin user.
	mux.HandleFunc("GET /api/v1/user/jellyfin/{guid}", h.serve(h.me))

	unlimited := map[string]any{"used": 0, "restricted": false}
	emptyWatchlist := map[string]any{"page": 1, "totalPages": 1, "totalResults": 0, "results": []any{}}
	mux.HandleFunc("GET /api/v1/user/{id}", h.forUser(func(r *http.Request, u auth.User) (response, error) {
		out, err := h.userWithCount(r.Context(), u)
		return response{body: out}, err
	}))
	// One pattern each would clash with the jellyfin lookup above.
	subroutes := map[string]http.HandlerFunc{
		"requests": h.forUser(func(r *http.Request, u auth.User) (response, error) {
			return h.requestsBy(r, u.ID)
		}),
		"quota":     h.fixed(map[string]any{"movie": unlimited, "tv": unlimited}),
		"watchlist": h.fixed(emptyWatchlist),
		"settings/permissions": h.forUser(func(_ *http.Request, u auth.User) (response, error) {
			return ok(map[string]int{"permissions": personOf(u).perm})
		}),
		"settings/notifications": h.fixed(map[string]any{
			"discordEnabled": false, "discordId": nil, "discordIds": []string{}, "notificationTypes": map[string]int{},
		}),
	}
	mux.HandleFunc("GET /api/v1/user/{id}/{part...}", func(w http.ResponseWriter, r *http.Request) {
		if handler, found := subroutes[r.PathValue("part")]; found {
			handler(w, r)
			return
		}
		h.unsupported(w, r)
	})
	mux.HandleFunc("GET /api/v1/discover/watchlist", h.fixed(emptyWatchlist))

	mux.HandleFunc("GET /api/v1/settings/main", h.fixed(publicSettings()))
	mux.HandleFunc("GET /api/v1/settings/about", h.serve(h.about))
	mux.HandleFunc("GET /api/v1/settings/notifications/webhook", h.fixed(map[string]any{
		"enabled": false, "types": 0, "options": map[string]string{"webhookUrl": "", "jsonPayload": ""},
	}))
	for service, mt := range map[string]settings.MediaType{"radarr": settings.MediaMovie, "sonarr": settings.MediaTV} {
		list := h.serve(func(r *http.Request) (response, error) { return h.servers(r, mt) })
		mux.HandleFunc("GET /api/v1/settings/"+service, list)
		mux.HandleFunc("GET /api/v1/service/"+service, list)
		mux.HandleFunc("GET /api/v1/service/"+service+"/{id}", h.adminOnly(func(r *http.Request) (response, error) {
			return h.serverDetails(r, mt)
		}))
	}
}

func publicSettings() map[string]any {
	return map[string]any{
		"initialized": true, "applicationTitle": "arrd", "applicationUrl": "",
		"localLogin": true, "mediaServerLogin": true, "newPlexLogin": false, "mediaServerType": mediaServerNotConfigured,
		"movie4kEnabled": false, "series4kEnabled": false,
		"partialRequestsEnabled": true, "enableSpecialEpisodes": true,
		"hideAvailable": false, "hideBlocklisted": false, "hideRequested": false,
		"cacheImages": false, "enablePushRegistration": false, "emailEnabled": false, "userEmailRequired": false,
		"discoverRegion": "", "streamingRegion": "", "originalLanguage": "", "locale": "en", "versionCheck": false,
	}
}

// user is Seerr's user. Null fields are required by some clients.
type user struct {
	ID                         int      `json:"id"`
	Email                      string   `json:"email"`
	Username                   string   `json:"username"`
	DisplayName                string   `json:"displayName"`
	PlexUsername               *string  `json:"plexUsername"`
	JellyfinUsername           *string  `json:"jellyfinUsername"`
	UserType                   int      `json:"userType"`
	Permissions                int      `json:"permissions"`
	Avatar                     string   `json:"avatar"`
	MovieQuotaLimit            *int     `json:"movieQuotaLimit"`
	MovieQuotaDays             *int     `json:"movieQuotaDays"`
	TVQuotaLimit               *int     `json:"tvQuotaLimit"`
	TVQuotaDays                *int     `json:"tvQuotaDays"`
	RecoveryLinkExpirationDate *string  `json:"recoveryLinkExpirationDate"`
	CreatedAt                  string   `json:"createdAt"`
	UpdatedAt                  string   `json:"updatedAt"`
	RequestCount               int      `json:"requestCount"`
	Warnings                   []string `json:"warnings"`
}

func userJSON(p person, requestCount int) user {
	return user{
		ID: int(p.id), Email: p.name + emailDomain, Username: p.name, DisplayName: p.name,
		UserType: userTypeLocal, Permissions: p.perm, Avatar: "/avatar.png",
		CreatedAt: userCreatedAt, UpdatedAt: userCreatedAt, RequestCount: requestCount, Warnings: []string{},
	}
}

func (h *handlers) userWithCount(ctx context.Context, u auth.User) (user, error) {
	c, err := h.catalogFor(ctx, u)
	if err != nil {
		return user{}, err
	}
	return userJSON(personOf(u), c.requestedBy(u.ID)), nil
}

func (h *handlers) me(r *http.Request) (response, error) {
	u, err := h.userWithCount(r.Context(), currentUser(r.Context()))
	return response{body: u}, err
}

// pathUser is the user named in the path: anyone for an admin, otherwise
// only the caller.
func (h *handlers) pathUser(r *http.Request) (auth.User, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return auth.User{}, err
	}
	if viewer := currentUser(r.Context()); !viewer.IsAdmin() && viewer.ID != id {
		return auth.User{}, fail(http.StatusForbidden, forbiddenMessage)
	}
	return h.userByID(r.Context(), id)
}

func (h *handlers) userByID(ctx context.Context, id int64) (auth.User, error) {
	u, err := h.svc.Auth.User(ctx, id)
	if errors.Is(err, apperr.ErrNotFound) {
		return auth.User{}, fail(http.StatusNotFound, "User not found.")
	}
	return u, err
}

func (h *handlers) forUser(e func(*http.Request, auth.User) (response, error)) http.HandlerFunc {
	return h.serve(func(r *http.Request) (response, error) {
		u, err := h.pathUser(r)
		if err != nil {
			return response{}, err
		}
		return e(r, u)
	})
}

// users lists every account to an admin, and a requester only their own.
func (h *handlers) users(r *http.Request) (response, error) {
	viewer := currentUser(r.Context())
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	all := []auth.User{viewer}
	if viewer.IsAdmin() {
		all = c.users
	}
	out := make([]user, len(all))
	for i, u := range all {
		out[i] = userJSON(personOf(u), c.requestedBy(u.ID))
	}
	p, err := paginate(r, out, 10)
	return response{body: p}, err
}

func (h *handlers) about(r *http.Request) (response, error) {
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	return ok(map[string]any{
		"version": apiVersion, "totalRequests": len(c.requests), "totalMediaItems": len(c.media()),
	})
}

// server is arrd presented as a Radarr or Sonarr server.
type server struct {
	ID              int    `json:"id"`
	Name            string `json:"name"`
	Is4K            bool   `json:"is4k"`
	IsDefault       bool   `json:"isDefault"`
	ActiveDirectory string `json:"activeDirectory"`
	ActiveProfileID int    `json:"activeProfileId"`
	ActiveTags      []int  `json:"activeTags"`
}

// arrdServer describes arrd as the server for the kind of title kept in
// folders; false if there are none.
func arrdServer(folders []settings.RootFolder) (server, bool) {
	for _, f := range folders {
		if f.IsDefault {
			return server{
				ID: serverID, Name: serverName, IsDefault: true,
				ActiveDirectory: f.Path, ActiveProfileID: profileID, ActiveTags: []int{},
			}, true
		}
	}
	return server{}, false
}

func (h *handlers) servers(r *http.Request, mt settings.MediaType) (response, error) {
	if !currentUser(r.Context()).IsAdmin() {
		return ok([]server{})
	}
	folders, err := h.svc.Settings.RootFolders(r.Context(), mt)
	if err != nil {
		return response{}, err
	}
	out := []server{}
	if s, found := arrdServer(folders); found {
		out = append(out, s)
	}
	return ok(out)
}

func (h *handlers) serverDetails(r *http.Request, mt settings.MediaType) (response, error) {
	folders, err := h.svc.Settings.RootFolders(r.Context(), mt)
	if err != nil {
		return response{}, err
	}
	s, found := arrdServer(folders)
	if !found || r.PathValue("id") != "0" {
		return response{}, fail(http.StatusNotFound, "No such server.")
	}
	type rootFolder struct {
		ID   int64  `json:"id"`
		Path string `json:"path"`
	}
	roots := make([]rootFolder, len(folders))
	for i, f := range folders {
		roots[i] = rootFolder{ID: f.ID, Path: f.Path}
	}
	return ok(map[string]any{
		"server": s, "rootFolders": roots, "tags": []any{},
		"profiles": []map[string]any{{"id": profileID, "name": serverName}},
	})
}

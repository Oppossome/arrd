package seerr

import (
	"context"
	"net/http"

	"generic-arr-project/internal/library/settings"
)

const (
	// apiVersion is the Seerr release whose API this follows. Clients check
	// it against the oldest version they support.
	apiVersion = "3.0.0"

	adminID     = 1
	adminIDText = "1"
	// permissionAdmin implies every other permission.
	permissionAdmin = 2
	userTypeLocal   = 2
	// adminCreatedAt stands in for a date arrd does not keep.
	adminCreatedAt = "1970-01-01T00:00:00Z"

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
	mux.HandleFunc("GET /api/v1/user/{id}", h.serve(func(*http.Request) (response, error) {
		return response{}, fail(http.StatusNotFound, "User not found.")
	}))
	// Clients that hold the API key look up the account of a Jellyfin user.
	mux.HandleFunc("GET /api/v1/user/jellyfin/{guid}", h.serve(h.me))

	const admin = "GET /api/v1/user/" + adminIDText
	unlimited := map[string]any{"used": 0, "restricted": false}
	emptyWatchlist := map[string]any{"page": 1, "totalPages": 1, "totalResults": 0, "results": []any{}}
	mux.HandleFunc(admin, h.serve(h.me))
	mux.HandleFunc(admin+"/requests", h.serve(h.listRequests))
	mux.HandleFunc(admin+"/quota", h.fixed(map[string]any{"movie": unlimited, "tv": unlimited}))
	mux.HandleFunc(admin+"/watchlist", h.fixed(emptyWatchlist))
	mux.HandleFunc("GET /api/v1/discover/watchlist", h.fixed(emptyWatchlist))
	mux.HandleFunc(admin+"/settings/permissions", h.fixed(map[string]int{"permissions": permissionAdmin}))
	mux.HandleFunc(admin+"/settings/notifications", h.fixed(map[string]any{
		"discordEnabled": false, "discordId": nil, "discordIds": []string{}, "notificationTypes": map[string]int{},
	}))

	mux.HandleFunc("GET /api/v1/settings/main", h.fixed(publicSettings()))
	mux.HandleFunc("GET /api/v1/settings/about", h.serve(h.about))
	mux.HandleFunc("GET /api/v1/settings/notifications/webhook", h.fixed(map[string]any{
		"enabled": false, "types": 0, "options": map[string]string{"webhookUrl": "", "jsonPayload": ""},
	}))
	for service, mt := range map[string]settings.MediaType{"radarr": settings.MediaMovie, "sonarr": settings.MediaTV} {
		list := h.serve(func(r *http.Request) (response, error) { return h.servers(r, mt) })
		mux.HandleFunc("GET /api/v1/settings/"+service, list)
		mux.HandleFunc("GET /api/v1/service/"+service, list)
		mux.HandleFunc("GET /api/v1/service/"+service+"/{id}", h.serve(func(r *http.Request) (response, error) {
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

func adminUser(requestCount int) user {
	return user{
		ID: adminID, Email: "admin@arrd.local", Username: "admin", DisplayName: "admin",
		UserType: userTypeLocal, Permissions: permissionAdmin, Avatar: "/avatar.png",
		CreatedAt: adminCreatedAt, UpdatedAt: adminCreatedAt, RequestCount: requestCount, Warnings: []string{},
	}
}

func (h *handlers) admin(ctx context.Context) (user, error) {
	c, err := h.loadCatalog(ctx)
	if err != nil {
		return user{}, err
	}
	return adminUser(len(c.requests())), nil
}

func (h *handlers) me(r *http.Request) (response, error) {
	u, err := h.admin(r.Context())
	return response{body: u}, err
}

func (h *handlers) users(r *http.Request) (response, error) {
	u, err := h.admin(r.Context())
	if err != nil {
		return response{}, err
	}
	p, err := paginate(r, []user{u}, 10)
	return response{body: p}, err
}

func (h *handlers) about(r *http.Request) (response, error) {
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	return ok(map[string]any{
		"version": apiVersion, "totalRequests": len(c.requests()), "totalMediaItems": len(c.media()),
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

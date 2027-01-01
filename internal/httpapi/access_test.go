package httpapi

import (
	"net/http"
	"testing"
)

func TestRequestersAreHeldToTheirRoutes(t *testing.T) {
	srv, _ := newTestServer(t)
	code, body := do(t, srv, "POST", "/api/v1/users", `{"username":"ana","password":"a long password","role":"requester"}`, true)
	if code != http.StatusCreated {
		t.Fatalf("create user = %d %v", code, body)
	}
	ana := newBrowser(t, srv)
	if resp := ana.do("POST", "/api/v1/auth/login", `{"username":"ANA","password":"a long password"}`, map[string]string{"Content-Type": "application/json"}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("login = %d", resp.StatusCode)
	}
	for _, path := range []string{"/api/v1/auth/session", "/api/v1/movies", "/api/v1/series", "/api/v1/requests"} {
		if resp := ana.do("GET", path, "", nil); resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, resp.StatusCode)
		}
	}
	for _, route := range []struct{ method, path string }{
		{"GET", "/api/v1/users"},
		{"GET", "/api/v1/queue"},
		{"GET", "/api/v1/indexers"},
		{"GET", "/api/v1/rootfolders?type=movie"},
		{"GET", "/api/v1/settings/general"},
		{"GET", "/api/v1/fs/dirs"},
		{"GET", "/api/v1/movies/1/releases"},
		{"POST", "/api/v1/movies"},
		{"DELETE", "/api/v1/movies/1"},
		{"DELETE", "/api/v1/users/1"},
		{"POST", "/api/v1/settings/api-key/regenerate"},
		{"POST", "/api/v1/requests/movie/900001/approve"},
		{"POST", "/api/v1/requests/movie/900001/decline"},
	} {
		if resp := ana.do(route.method, route.path, "", nil); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s %s = %d, want 403", route.method, route.path, resp.StatusCode)
		}
	}
}

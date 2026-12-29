package httpapi

import (
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
)

func TestSettingsRoundTrip(t *testing.T) {
	srv, base := newTestServer(t)
	code, body := do(t, srv, "GET", "/api/v1/settings/downloads", "", true)
	if code != http.StatusOK || body["network"] != nil || body["import_mode"] != "hardlink" {
		t.Fatalf("get = %d %v", code, body)
	}
	dir := filepath.Join(base, "data", "dl", "complete")
	put := fmt.Sprintf(`{"incomplete_dir":%q,"complete_dir":%q,"import_mode":"copy"}`, filepath.Join(base, "data", "dl", "incomplete"), dir)
	code, body = do(t, srv, "PUT", "/api/v1/settings/downloads", put, true)
	if code != http.StatusOK || body["settings"].(map[string]any)["import_mode"] != "copy" {
		t.Fatalf("put = %d %v", code, body)
	}

	code, body = do(t, srv, "POST", "/api/v1/indexers", `{"name":"p","definition":"examplesite","settings":{"base_url":"http://site.invalid/","apikey":"s"}}`, true)
	if code != http.StatusCreated || fmt.Sprint(body["secrets_set"]) != "[apikey]" || body["settings"].(map[string]any)["apikey"] != nil {
		t.Fatalf("create indexer = %d %v", code, body)
	}
}

func TestSeedingSettingsRoundTrip(t *testing.T) {
	srv, _ := newTestServer(t)
	const path = "/api/v1/settings/seeding"
	want := func(step string, code int, body map[string]any, ratio, hours, kb float64) {
		t.Helper()
		if code != http.StatusOK || body["ratio_limit"] != ratio || body["time_limit_hours"] != hours || body["upload_limit_kb"] != kb {
			t.Fatalf("%s = %d %v", step, code, body)
		}
	}
	code, body := do(t, srv, "GET", path, "", true)
	want("defaults", code, body, 0, 0, 0)
	code, body = do(t, srv, "PUT", path, `{"ratio_limit":1.25,"time_limit_hours":72,"upload_limit_kb":500}`, true)
	want("put", code, body, 1.25, 72, 500)
	code, body = do(t, srv, "GET", path, "", true)
	want("get", code, body, 1.25, 72, 500)

	if code, _ := do(t, srv, "PUT", path, `{"ratio_limit":1}`, true); code != http.StatusBadRequest {
		t.Errorf("put without every limit = %d, want 400", code)
	}
	if code, _ := do(t, srv, "PUT", path, `{"ratio_limit":-1,"time_limit_hours":0,"upload_limit_kb":0}`, true); code/100 != 4 {
		t.Errorf("negative ratio = %d, want a client error", code)
	}
}

// stubNetwork applies LAN settings without touching sockets.
type stubNetwork struct{ lan bool }

func (s *stubNetwork) ApplyLAN(enabled bool) error { s.lan = enabled; return nil }
func (s *stubNetwork) Hostname() string            { return "arrd.local" }
func (s *stubNetwork) LANURL() string {
	if !s.lan {
		return ""
	}
	return "http://arrd.local:8484"
}

func TestNetworkSettingsRoundTrip(t *testing.T) {
	srv, _ := newTestServer(t)
	srv.svc.Settings.SetNetworkApplier(&stubNetwork{})

	code, body := do(t, srv, "GET", "/api/v1/settings/network", "", true)
	if code != http.StatusOK || body["expose_lan"] != false || body["hostname"] != "arrd.local" || body["lan_url"] != nil {
		t.Fatalf("get = %d %v", code, body)
	}
	code, body = do(t, srv, "PUT", "/api/v1/settings/network", `{"expose_lan":true}`, true)
	if code != http.StatusOK || body["expose_lan"] != true || body["lan_url"] != "http://arrd.local:8484" {
		t.Fatalf("put = %d %v", code, body)
	}
	if code, _ := do(t, srv, "PUT", "/api/v1/settings/network", `{"expose_lan":true}`, false); code != http.StatusUnauthorized {
		t.Errorf("unauthenticated put = %d", code)
	}
}

package httpapi

import (
	"net/http"
	"testing"
	"time"
)

func TestDiskImportAPI(t *testing.T) {
	srv, _ := newTestServer(t)
	code, body := do(t, srv, "GET", "/api/v1/disk-import", "", true)
	if code != http.StatusOK || body["state"] != "idle" {
		t.Fatalf("before a scan = %d %v", code, body)
	}
	if code, body = do(t, srv, "POST", "/api/v1/disk-import", `{"items":[{"id":1,"tmdb_id":900001}]}`, true); code != http.StatusConflict {
		t.Errorf("import without a scan = %d %v, want 409", code, body)
	}
	if code, body = do(t, srv, "POST", "/api/v1/disk-import/scan", `{"root_folder_id":999}`, true); code != http.StatusNotFound {
		t.Errorf("scan of an unknown folder = %d %v, want 404", code, body)
	}
	if code, body = do(t, srv, "POST", "/api/v1/disk-import/scan", `{}`, true); code != http.StatusAccepted {
		t.Fatalf("scan = %d %v, want 202", code, body)
	}
	for deadline := time.Now().Add(10 * time.Second); body["state"] == "scanning" && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		_, body = do(t, srv, "GET", "/api/v1/disk-import", "", true)
	}
	if body["state"] != "ready" || body["total"] != float64(0) {
		t.Errorf("after scanning empty folders = %v", body)
	}
}

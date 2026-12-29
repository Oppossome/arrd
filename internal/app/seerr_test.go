package app

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/rs/zerolog"

	"generic-arr-project/internal/testutil"
)

func echoPath(name string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, name+" "+r.URL.Path)
	})
}

func getBody(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer testutil.Close(t, resp.Body)
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSeerrIsServedUnderPrefixAndOnItsOwnAddress(t *testing.T) {
	log := new(zerolog.Nop())
	seerr := echoPath("seerr")
	main, err := startSeerr("127.0.0.1:0", withSeerr(echoPath("arrd"), seerr), log)
	if err != nil {
		t.Fatal(err)
	}
	own, err := startSeerr("127.0.0.1:0", seerr, log)
	if err != nil {
		t.Fatal(err)
	}
	for url, want := range map[string]string{
		"http://" + main.addr.String() + "/seerr/api/v1/status": "seerr /api/v1/status",
		"http://" + main.addr.String() + "/api/v1/status":       "arrd /api/v1/status",
		"http://" + own.addr.String() + "/api/v1/status":        "seerr /api/v1/status",
	} {
		if got := getBody(t, url); got != want {
			t.Errorf("GET %s = %q, want %q", url, got, want)
		}
	}

	if _, err := startSeerr(own.addr.String(), seerr, log); err == nil {
		t.Error("a taken address was accepted")
	}
	for _, s := range []*seerrServer{main, own, nil} {
		if err := s.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	}
}

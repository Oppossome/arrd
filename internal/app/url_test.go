package app

import "testing"

func TestBrowseURL(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:8484":  "http://127.0.0.1:8484",
		":8484":           "http://127.0.0.1:8484",
		"0.0.0.0:8484":    "http://127.0.0.1:8484",
		"[::]:8484":       "http://[::1]:8484",
		"example.test:80": "http://example.test:80",
	}
	for listen, want := range cases {
		if got := browseURL(listen); got != want {
			t.Errorf("browseURL(%q) = %q, want %q", listen, got, want)
		}
	}
}

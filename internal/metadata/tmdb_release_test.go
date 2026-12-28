package metadata

import (
	"encoding/json"
	"testing"
)

func TestFirstHomeRelease(t *testing.T) {
	var r tmdbReleaseDates
	err := json.Unmarshal([]byte(`{"results":[
		{"iso_3166_1":"QQ","release_dates":[{"type":3,"release_date":"2026-01-10T00:00:00.000Z"},{"type":5,"release_date":"2026-06-01T00:00:00.000Z"}]},
		{"iso_3166_1":"ZZ","release_dates":[{"type":1,"release_date":"2026-01-02T00:00:00.000Z"},{"type":4,"release_date":"2026-04-20T00:00:00.000Z"},{"type":4,"release_date":""}]}]}`), &r)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.firstHomeRelease(); got != "2026-04-20" {
		t.Errorf("first home release = %q, want the earliest digital one, 2026-04-20", got)
	}
	if got := (tmdbReleaseDates{}).firstHomeRelease(); got != "" {
		t.Errorf("without dates = %q, want none", got)
	}
}

func TestAvailableFrom(t *testing.T) {
	tests := []struct{ name, premiere, home, want string }{
		{"listed", "2026-01-10", "2026-02-20", "2026-02-20"},
		{"estimated from the premiere", "2026-01-10", "", "2026-04-10"},
		{"a reissue years later says nothing", "1999-03-31", "2019-05-01", "1999-06-29"},
		{"home release only", "", "2026-02-20", "2026-02-20"},
		{"no dates", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := availableFrom(tt.premiere, tt.home); got != tt.want {
				t.Errorf("availableFrom(%q, %q) = %q, want %q", tt.premiere, tt.home, got, tt.want)
			}
		})
	}
}

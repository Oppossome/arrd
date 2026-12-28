package diskimport

import (
	"testing"

	"generic-arr-project/internal/library/settings"
)

func TestBestName(t *testing.T) {
	tests := []struct {
		names []string
		title string
		year  int
	}{
		{[]string{"Watchlist", "The.Glass.Orchard.1999.1080p.BluRay.x264-GRP"}, "The Glass Orchard", 1999},
		{[]string{"Paper Lanterns"}, "Paper Lanterns", 0},
		{[]string{"Station 2087"}, "Station 2087", 0},
		{[]string{"The Glass Orchard (1999) {tmdb-900001}"}, "The Glass Orchard", 1999},
		{[]string{"---"}, "", 0},
	}
	for _, tt := range tests {
		if title, year := bestName(tt.names, 2026); title != tt.title || year != tt.year {
			t.Errorf("bestName(%q) = %q %d, want %q %d", tt.names, title, year, tt.title, tt.year)
		}
	}
}

func TestChoose(t *testing.T) {
	mk := func(id int64, name string, year int) title {
		return title{Match: Match{TMDBID: id, Title: name, Year: year}}
	}
	orchard, remake := mk(1, "The Glass Orchard", 1999), mk(2, "The Glass Orchard", 2025)
	translated := title{Match: Match{TMDBID: 3, Title: "Paper Lanterns", Year: 2004}, original: "Papierlaternen"}
	tests := []struct {
		name   string
		titles []title
		search string
		year   int
		want   int64
		doubt  string
	}{
		{"exact", []title{remake, orchard}, "the glass orchard", 1999, 1, ""},
		{"a year off", []title{orchard, remake}, "The Glass Orchard", 2000, 1, ""},
		{"original title", []title{translated}, "Papierlaternen", 2004, 3, ""},
		{"only one, no year", []title{orchard}, "The Glass Orchard", 0, 1, ""},
		{"several, no year", []title{orchard, remake}, "The Glass Orchard", 0, 1, "The name has no year, and more than one movie has this title."},
		{"same year twice", []title{orchard, mk(4, "The Glass Orchard", 1999)}, "The Glass Orchard", 1999, 1, "More than one movie has this title and year."},
		{"wrong year", []title{remake}, "The Glass Orchard", 2019, 2, "The name says 2019, but this movie is from 2025."},
		{"other name", []title{translated, orchard}, "Glass Orchards", 1999, 1, "The name on disk is different."},
		{"nothing", nil, "The Glass Orchard", 1999, 0, "No movie has this name."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, doubt := choose(tt.titles, tt.search, tt.year, settings.MediaMovie)
			var id int64
			if m != nil {
				id = m.TMDBID
			}
			if id != tt.want || doubt != tt.doubt {
				t.Errorf("choose = %d %q, want %d %q", id, doubt, tt.want, tt.doubt)
			}
		})
	}
}

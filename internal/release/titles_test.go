package release

import "testing"

// One of the titles in a release name is enough to match a series.
func TestMatchesSeriesByOtherTitle(t *testing.T) {
	series := SeriesTarget{Title: "Even the Harbor Has Its Watch!", OriginalTitle: "港の番", Year: 2019}
	for name, want := range map[string]bool{
		"[PIKA] Minato ni mo Ban wa Aru! - S01E01 [BD 1080p 10bit HEVC AAC] | Even the Harbor Has Its Watch!": true,
		"[PIKA] Even the Harbor Has Its Watch! | Minato ni mo Ban wa Aru! - S01E01 [1080p]":                   true,
		"[PIKA] Minato ni mo Ban wa Aru! / Even the Harbor Has Its Watch! - S01E01 [1080p]":                   true,
		"[PIKA] Minato ni mo Ban wa Aru! (Even the Harbor Has Its Watch!) - S01E01 [1080p]":                   true,
		"[PIKA] Minato ni mo Ban wa Aru! S01 [1080p] | Even the Harbor Has Its Watch! Season 1 [BD]":          true,
		"[PIKA] Minato ni mo Ban wa Aru! - S01E01 [1080p] | Even the Harbor Has Its Watch! (2019)":            true,
		"[PIKA] 港の番 | Minato ni mo Ban wa Aru! - S01E01 [1080p]":                                              true,

		"[PIKA] Minato ni mo Ban wa Aru! - S01E01 [1080p]":                                       false,
		"[PIKA] Minato ni mo Ban wa Aru! - S01E01 [1080p] | Even the Harbor Has Its Watch! Live": false,
		"[PIKA] Minato ni mo Ban wa Aru! 2004 S01E01 [1080p] | Even the Harbor Has Its Watch!":   false,
	} {
		if ok, why := MatchesSeries(Parse(name), series); ok != want {
			t.Errorf("%s: %v (%s), want %v", name, ok, why, want)
		}
	}
	if ok, _ := MatchesSeries(Parse("[PIKA] Ga Shoujo - S01E01 [1080p] | Moth-Girl"), SeriesTarget{Title: "Moth-Girl"}); !ok {
		t.Error("a hyphenated title was read as a title and a group")
	}
	if ok, _ := MatchesSeries(Parse("Harbor Watch (US) - S01E01 [1080p]"), SeriesTarget{Title: "US"}); ok {
		t.Error("a country tag was read as a title")
	}
}

package release

import "testing"

func TestEpisodeNumber(t *testing.T) {
	titles := []string{"Harbor Watch", "Station", "Station 2087", "Area 12", "Minato no Ban"}
	for name, want := range map[string]int{
		"[PIKA] Harbor Watch 12 - Road Works [480p DVD Dual-Audio] [AAAA0012].mkv": 12,
		"[PIKA] Harbor Watch 03 - Low Tide (Part 2) [480p] [AAAA0003].mkv":                    3,
		"[PIKA] Harbor Watch - 07 [1080p].mkv":                                                7,
		"[PIKA] Harbor_Watch_-_07v2_[1080p].mkv":                                              7,
		"Harbor Watch Episode 9.mkv":                                                          9,
		"Harbor.Watch.104.720p.mkv":                                                           104,
		"[PIKA] Minato no Ban - 05 [720p].mkv":                                                5,
		"[PIKA] Station 2087 - 03 [720p].mkv":                                                 3,
		"[PIKA] Area 12 - 04 [720p].mkv":                                                      4,

		"[PIKA] Area 12 [720p].mkv":             0, // the title's own number
		"[PIKA] Harbor Watch 2 - 05 [720p].mkv": 0, // a second season?
		"[PIKA] Harbor Watch - 07.5 [720p].mkv": 0, // a recap
		"[PIKA] Harbor Watch 01-02 [720p].mkv":  0,
		"[PIKA] Harbor Watch - 00 [720p].mkv":   0,
		"[PIKA] Harbor Watch [480p].mkv":        0,
		"[PIKA] Harbor Watch NCOP 01.mkv":       0,
		"[PIKA] Harbor Watch Live 01.mkv":       0,
		"12.mkv":                                0,
	} {
		if got, ok := EpisodeNumber(name, titles); got != want || ok != (want != 0) {
			t.Errorf("%s: %d, %v; want %d", name, got, ok, want)
		}
	}
}

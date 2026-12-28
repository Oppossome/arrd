package acquire

import (
	"path/filepath"
	"slices"
	"strings"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/release"
	"generic-arr-project/internal/store/db"
)

// episodeNames reads which episodes the files of one download hold.
type episodeNames struct {
	release release.Info
	only    bool     // the download has a single video
	titles  []string // what files may call the series
	// season is what a number without a season belongs to; nil if unclear.
	season *int
}

// newEpisodeNames prepares to read the names of videos, from a release
// expected to contain the given episodes. all lists the series' episodes.
func newEpisodeNames(info release.Info, series db.Series, videos []importer.File, expected, all []db.Episode) episodeNames {
	n := episodeNames{
		release: info, only: len(videos) == 1,
		titles: []string{series.Title, series.OriginalTitle, info.Title},
	}
	season := int(expected[0].Season)
	if slices.ContainsFunc(expected, func(e db.Episode) bool { return int(e.Season) != season }) {
		return n
	}
	// Numbers beyond a later season's last episode mean that the files are
	// numbered through the whole series, so none of them is this season's.
	if season > 1 && n.highestNumber(videos) > lastEpisode(all, season) {
		return n
	}
	n.season = &season
	return n
}

func (n episodeNames) highestNumber(videos []importer.File) int {
	highest := 0
	for _, f := range videos {
		number, _ := release.EpisodeNumber(filepath.Base(f.Path), n.titles)
		highest = max(highest, number)
	}
	return highest
}

func lastEpisode(all []db.Episode, season int) int {
	last := 0
	for _, e := range all {
		if int(e.Season) == season {
			last = max(last, int(e.Episode))
		}
	}
	return last
}

// read finds the season and episodes of a file: from its name, then its
// folders, then a number without a season in its name, then (for a
// single-file download) the release.
func (n episodeNames) read(path string) release.Info {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for _, part := range slices.Backward(parts) {
		info := release.Parse(part)
		if info.IsTV && !info.SeasonPack && len(info.Episodes) > 0 {
			return info
		}
	}
	if number, ok := release.EpisodeNumber(parts[len(parts)-1], n.titles); ok {
		if season := n.seasonOf(parts[:len(parts)-1]); season != nil {
			return release.Info{IsTV: true, Season: *season, Episodes: []int{number}}
		}
	}
	if n.only {
		return n.release
	}
	return release.Info{}
}

// seasonOf is the season the innermost of folders names, else the
// download's.
func (n episodeNames) seasonOf(folders []string) *int {
	for _, folder := range slices.Backward(folders) {
		if info := release.Parse(folder); info.SeasonPack && !info.MultiSeason {
			return &info.Season
		}
	}
	return n.season
}

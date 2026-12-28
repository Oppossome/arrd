package acquire

import (
	"cmp"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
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
	all     []db.Episode
	// season is what a number without a season belongs to; nil if unclear.
	season *int
	// regular lists the episodes that numbers count through, across
	// seasons; nil if they do not.
	regular []db.Episode
	// called finds the episodes with a (normalized) title.
	called map[string][]db.Episode
}

// placeholderTitle is what TMDB calls an episode without a title.
var placeholderTitle = regexp.MustCompile(`^episode\d+$`)

func (si seriesImport) names() episodeNames {
	info := release.Parse(si.download.ReleaseTitle)
	n := episodeNames{
		release: info, only: len(si.videos) == 1, all: si.all,
		titles: append([]string{si.series.Title, si.series.OriginalTitle, info.Title}, info.OtherTitles()...),
		called: map[string][]db.Episode{},
	}
	for _, e := range si.all {
		if title := release.NormalizeTitle(e.Title); title != "" && !placeholderTitle.MatchString(title) {
			n.called[title] = append(n.called[title], e)
		}
	}
	n.setCounting(si.videos, si.expected)
	return n
}

// setCounting works out what the numbers of files without a season count:
// the episodes of one season, or those of the whole series.
func (n *episodeNames) setCounting(videos []importer.File, expected []db.Episode) {
	first, last := seasonRange(expected)
	lowest, highest := n.numberRange(videos)
	regular := regularEpisodes(n.all)
	before := countBefore(regular, first)
	if first != last {
		if highest <= len(regular) && (before == 0 || lowest > before) {
			n.regular = regular
		}
		return
	}
	inSeason := lastEpisode(n.all, first)
	if highest <= inSeason {
		n.season = &first
		return
	}
	// More files than the season has episodes: either they count through the
	// series, up to the end of a season, or some of them are not episodes.
	continues := before > 0 && lowest > before && highest <= len(regular)
	if first > 0 && (continues || highest >= before+inSeason && endsSeason(regular, highest)) {
		n.regular = regular
		return
	}
	if first <= 1 {
		n.season = &first
	}
}

// seasonRange is the first and last season of eps; specials only count if
// there is nothing else.
func seasonRange(eps []db.Episode) (first, last int) {
	regular := regularEpisodes(eps)
	if len(regular) == 0 {
		return 0, 0
	}
	return int(regular[0].Season), int(regular[len(regular)-1].Season)
}

// regularEpisodes returns eps without specials, in order.
func regularEpisodes(eps []db.Episode) []db.Episode {
	out := slices.DeleteFunc(slices.Clone(eps), func(e db.Episode) bool { return e.Season == 0 })
	slices.SortFunc(out, func(a, b db.Episode) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Episode, b.Episode))
	})
	return out
}

// countBefore is how many of the regular episodes come before season.
func countBefore(regular []db.Episode, season int) int {
	i := slices.IndexFunc(regular, func(e db.Episode) bool { return int(e.Season) >= season })
	return max(i, 0)
}

// endsSeason reports whether the numberth regular episode is the last of
// its season.
func endsSeason(regular []db.Episode, number int) bool {
	return number == len(regular) || number < len(regular) && regular[number-1].Season != regular[number].Season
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

// numberRange is the lowest and highest number of the files whose season is
// not stated; 0 as the highest if there are none.
func (n *episodeNames) numberRange(videos []importer.File) (lowest, highest int) {
	lowest = math.MaxInt
	for _, f := range videos {
		parts := pathParts(f.Path)
		if _, ok := statedEpisode(parts); ok || folderSeason(parts) != nil {
			continue
		}
		if number, ok := release.EpisodeNumber(parts[len(parts)-1], n.titles); ok {
			lowest, highest = min(lowest, number), max(highest, number)
		}
	}
	return lowest, highest
}

func pathParts(path string) []string { return strings.Split(filepath.ToSlash(path), "/") }

// statedEpisode is the season and episode given by a file's name, else by
// its innermost folder that does.
func statedEpisode(parts []string) (release.Info, bool) {
	for _, part := range slices.Backward(parts) {
		if info := release.Parse(part); statesEpisode(info) {
			return info, true
		}
	}
	return release.Info{}, false
}

func statesEpisode(info release.Info) bool {
	return info.IsTV && !info.SeasonPack && len(info.Episodes) > 0
}

// folderSeason is the season the innermost folder of a file names, if any.
func folderSeason(parts []string) *int {
	for _, folder := range slices.Backward(parts[:len(parts)-1]) {
		if info := release.Parse(folder); info.SeasonPack && !info.MultiSeason {
			return &info.Season
		}
	}
	return nil
}

func (n episodeNames) episode(season, number int) (db.Episode, bool) {
	i := slices.IndexFunc(n.all, func(e db.Episode) bool { return int(e.Season) == season && int(e.Episode) == number })
	if i < 0 {
		return db.Episode{}, false
	}
	return n.all[i], true
}

// lookUp finds the episodes info states; why says which one is unknown.
func (n episodeNames) lookUp(info release.Info) (eps []db.Episode, why string) {
	for _, number := range info.Episodes {
		e, ok := n.episode(info.Season, number)
		if !ok {
			return nil, fmt.Sprintf("S%02dE%02d is not a known episode", info.Season, number)
		}
		eps = append(eps, e)
	}
	return eps, ""
}

// numbered finds the episode that the number of a file at parts stands for;
// why says what is wrong if there is none.
func (n episodeNames) numbered(number int, parts []string) (e db.Episode, why string) {
	season := folderSeason(parts)
	if season == nil {
		season = n.season
	}
	var ok bool
	switch {
	case folderSeason(parts) == nil && n.regular != nil:
		if ok = number <= len(n.regular); ok {
			e = n.regular[number-1]
		}
	case season != nil:
		e, ok = n.episode(*season, number)
	default:
		return e, "Can’t tell which season its number belongs to"
	}
	if !ok {
		return e, fmt.Sprintf("Number %d is not a known episode", number)
	}
	return e, ""
}

// titled finds the only episode with the title a file name gives.
func (n episodeNames) titled(name string) (db.Episode, bool) {
	eps := n.called[release.NormalizeTitle(release.EpisodeName(name, n.titles))]
	if len(eps) != 1 {
		return db.Episode{}, false
	}
	return eps[0], true
}

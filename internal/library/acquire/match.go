package acquire

import (
	"fmt"
	"slices"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/release"
	"generic-arr-project/internal/store/db"
)

// MatchBasis is how arrd knew which episode a file holds.
type MatchBasis string

const (
	MatchedByCode   MatchBasis = "code"   // the name states the season and episode
	MatchedByTitle  MatchBasis = "title"  // the name has the episode's title
	MatchedByNumber MatchBasis = "number" // the name has a number without a season
)

// fileMatch is what arrd makes of one video file.
type fileMatch struct {
	file     importer.File
	number   int          // without a season; 0 if its name has none
	coded    bool         // its name states a season and episode
	episodes []db.Episode // empty if it can't tell
	by       MatchBasis
	reason   string
	// suggested is an episode it may be, if arrd is not sure enough.
	suggested *db.Episode
	leftOut   bool // not meant to be imported, so there is nothing to ask
}

func (m fileMatch) numbered() bool { return m.number > 0 || m.coded }

func (m fileMatch) as(by MatchBasis, reason string, eps ...db.Episode) fileMatch {
	m.by, m.reason, m.episodes = by, reason, eps
	return m
}

func episodeCode(e db.Episode) string { return fmt.Sprintf("S%02dE%02d", e.Season, e.Episode) }

// match reads which episode f holds: from the season and episode in its
// name or folders, then a number without a season, then (for a single-file
// download) the release, then the episode's title. A number and a title
// that disagree are left to the user.
func (n episodeNames) match(f importer.File) fileMatch {
	parts := pathParts(f.Path)
	name := parts[len(parts)-1]
	m := fileMatch{file: f}
	if info, ok := statedEpisode(parts); ok {
		return n.matchCode(m, info)
	}
	titled, hasTitle := n.titled(name)
	why := "No number in its name"
	if number, ok := release.EpisodeNumber(name, n.titles); ok {
		m.number = number
		var e db.Episode
		if e, why = n.numbered(number, parts); why == "" {
			return m.compare(e, titled, hasTitle)
		}
	}
	if n.only && statesEpisode(n.release) {
		return n.matchCode(m, n.release)
	}
	if hasTitle {
		return m.as(MatchedByTitle, "Its name is that of "+episodeCode(titled), titled)
	}
	if kind := release.Extra(name, n.titles); kind != "" {
		m.leftOut, why = true, "Looks like "+kind
	}
	m.reason = why
	return m
}

func (n episodeNames) matchCode(m fileMatch, info release.Info) fileMatch {
	m.coded = true
	eps, why := n.lookUp(info)
	if why != "" {
		m.reason = why
		return m
	}
	return m.as(MatchedByCode, "Its name says "+episodeCode(eps[0]), eps...)
}

// compare settles a file whose number stands for e and whose name may be
// the title of an episode.
func (m fileMatch) compare(e, titled db.Episode, hasTitle bool) fileMatch {
	switch {
	case !hasTitle:
		return m.as(MatchedByNumber, "Its number fits "+episodeCode(e), e)
	case titled.Season == e.Season && titled.Episode == e.Episode:
		return m.as(MatchedByTitle, "Number and episode name agree", e)
	default:
		m.suggested = &titled
		m.reason = fmt.Sprintf("Its number fits %s, but its name is that of %s", episodeCode(e), episodeCode(titled))
		return m
	}
}

// match reads every video of the download.
func (si seriesImport) match(names episodeNames) []fileMatch {
	matches := make([]fileMatch, len(si.videos))
	for i, f := range si.videos {
		matches[i] = names.match(f)
	}
	names.suggestGap(matches)
	return matches
}

// suggestGap offers the one number a batch skips to the one file that has
// no number.
func (n episodeNames) suggestGap(matches []fileMatch) {
	open := -1
	present := map[int]bool{}
	for i, m := range matches {
		if m.number > 0 {
			present[m.number] = true
		} else if len(m.episodes) == 0 && !m.leftOut && !m.coded {
			if open >= 0 {
				return
			}
			open = i
		}
	}
	gap, ok := onlyGap(present)
	if open < 0 || !ok {
		return
	}
	if e, why := n.numbered(gap, pathParts(matches[open].file.Path)); why == "" {
		matches[open].suggested = &e
		matches[open].reason = fmt.Sprintf("No number in its name. The others skip %d, which would be %s", gap, episodeCode(e))
	}
}

// onlyGap finds the single number missing between the lowest and highest
// of numbers.
func onlyGap(numbers map[int]bool) (int, bool) {
	if len(numbers) < 2 {
		return 0, false
	}
	lowest, highest, sum := 0, 0, 0
	for n := range numbers {
		if lowest == 0 || n < lowest {
			lowest = n
		}
		highest = max(highest, n)
		sum += n
	}
	if highest-lowest != len(numbers) {
		return 0, false
	}
	return (lowest+highest)*(highest-lowest+1)/2 - sum, true
}

// wanted returns the episodes of m that do not keep the file they have.
func (si seriesImport) wanted(m fileMatch) []db.Episode {
	return slices.DeleteFunc(slices.Clone(m.episodes), si.keeps)
}

// toMatch is how many files the user must match before the download can be
// imported: none if arrd can place everything it is meant to bring in.
func (si seriesImport) toMatch(matches []fileMatch) int {
	uses := map[int64]int{}
	placeable := false
	for _, m := range matches {
		placeable = placeable || len(m.episodes) > 0
		for _, e := range si.wanted(m) {
			uses[e.ID]++
		}
	}
	unmatched, shared := 0, 0
	for _, m := range matches {
		if len(m.episodes) == 0 && !m.leftOut {
			unmatched++
		} else if slices.ContainsFunc(si.wanted(m), func(e db.Episode) bool { return uses[e.ID] > 1 }) {
			shared++
		}
	}
	incomplete := slices.ContainsFunc(si.expected, func(e db.Episode) bool { return !si.keeps(e) && uses[e.ID] == 0 })
	if shared > 0 || unmatched > 0 && (incomplete || !placeable) {
		return unmatched + shared
	}
	return 0
}

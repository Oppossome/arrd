package release

import (
	"regexp"
	"strings"
)

var (
	// 12, 012, 12v2 (a corrected version)
	episodeNumber = regexp.MustCompile(`^(\d{1,3})(?:v\d)?$`)
	bareNumber    = regexp.MustCompile(`^\d{1,3}$`)
)

// EpisodeNumber finds the episode in a file name that gives a number but no
// season, as fansub releases do: "[Group] Title 12 - Name" or
// "[Group] Title - 12v2". The number must directly follow one of titles, so
// that numbers in titles and episode names are not mistaken for it.
func EpisodeNumber(name string, titles []string) (int, bool) {
	name = groupPrefix.ReplaceAllString(videoExt.ReplaceAllString(strings.TrimSpace(name), ""), "")
	tokens := strings.Fields(separators.ReplaceAllString(bracketed.ReplaceAllString(name, " "), " "))
	// The longest title wins: "Station 2087 - 03" is not episode 2087.
	for end := len(tokens) - 1; end > 0; end-- {
		if isOneOf(strings.Join(tokens[:end], " "), titles) {
			return leadingNumber(tokens[end:])
		}
	}
	return 0, false
}

func isOneOf(title string, titles []string) bool {
	normal := NormalizeTitle(title)
	for _, t := range titles {
		if normal != "" && normal == NormalizeTitle(t) {
			return true
		}
	}
	return false
}

// leadingNumber reads the episode number that tokens start with. A second
// number right after it makes it unclear which one is the episode
// ("2 - 05", "07.5"), so there is none then.
func leadingNumber(tokens []string) (int, bool) {
	tokens = skipDash(tokens)
	if len(tokens) > 1 && (strings.EqualFold(tokens[0], "episode") || strings.EqualFold(tokens[0], "ep")) {
		tokens = tokens[1:]
	}
	if len(tokens) == 0 {
		return 0, false
	}
	m := episodeNumber.FindStringSubmatch(strings.ToLower(tokens[0]))
	if m == nil {
		return 0, false
	}
	if rest := skipDash(tokens[1:]); len(rest) > 0 && bareNumber.MatchString(rest[0]) {
		return 0, false
	}
	n := atoi(m[1])
	return n, n > 0
}

func skipDash(tokens []string) []string {
	for len(tokens) > 0 && (tokens[0] == "-" || tokens[0] == "–") {
		tokens = tokens[1:]
	}
	return tokens
}

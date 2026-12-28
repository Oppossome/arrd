package release

import (
	"regexp"
	"strings"
)

var (
	// 12, 012, 12v2 (a corrected version)
	episodeNumber = regexp.MustCompile(`^(\d{1,3})(?:v\d)?$`)
	bareNumber    = regexp.MustCompile(`^\d{1,3}$`)

	// What an extra is called: alone, or numbered. Only a name that says it
	// has no credits may go on, since episodes are called "Opening Night" too.
	extras = []struct {
		name *regexp.Regexp
		kind string
	}{
		{regexp.MustCompile(`^(?:(?i:nc|creditless |clean |textless )(?i:opening|op) ?\d*(?: .*)?|(?:OP|(?i:opening)) ?\d*)$`), "an opening"},
		{regexp.MustCompile(`^(?:(?i:nc|creditless |clean |textless )(?i:ending|ed) ?\d*(?: .*)?|(?:ED|(?i:ending)) ?\d*)$`), "an ending"},
		{regexp.MustCompile(`^(?i:(?:dvd |bd |disc )?menu) ?\d*$`), "a menu"},
		{regexp.MustCompile(`^(?:(?i:trailer|teaser|preview|promo)|PV|CM) ?\d*$`), "a trailer"},
		{regexp.MustCompile(`^(?i:extras?|bonus|featurette|interview|behind the scenes|making of) ?\d*$`), "an extra"},
	}
)

// EpisodeNumber finds the episode in a file name that gives a number but no
// season, as fansub releases do: "[Group] Title 12 - Name" or
// "[Group] Title - 12v2". The number must directly follow one of titles, so
// that numbers in titles and episode names are not mistaken for it.
func EpisodeNumber(name string, titles []string) (int, bool) {
	rest, ok := afterTitle(nameTokens(name), titles)
	if !ok {
		return 0, false
	}
	n, _ := leadingNumber(rest)
	return n, n > 0
}

// EpisodeName is what a file name calls its episode: the words after the
// series title and the number (each if there is one), up to the quality or
// a tag in square brackets. It is empty if there are none.
func EpisodeName(name string, titles []string) string {
	untagged, _, _ := strings.Cut(withoutGroup(name), "[")
	tokens := nameTokens(untagged)
	if isOneOf(strings.Join(tokens, " "), titles) {
		return ""
	}
	if rest, ok := afterTitle(tokens, titles); ok {
		tokens = skipDash(rest)
		if n, after := leadingNumber(rest); n > 0 {
			tokens = after
		}
	}
	return Parse(strings.Join(tokens, " ")).Title
}

// Extra says what a video that is no episode looks like ("an opening"), from
// its file name; empty if it does not look like an extra.
func Extra(name string, titles []string) string {
	called := EpisodeName(name, titles)
	for _, e := range extras {
		if e.name.MatchString(called) {
			return e.kind
		}
	}
	return ""
}

// withoutGroup strips the extension and a leading "[Group]".
func withoutGroup(name string) string {
	return groupPrefix.ReplaceAllString(videoExt.ReplaceAllString(strings.TrimSpace(name), ""), "")
}

func nameTokens(name string) []string {
	return strings.Fields(separators.ReplaceAllString(bracketed.ReplaceAllString(withoutGroup(name), " "), " "))
}

// afterTitle returns the tokens that follow the series title, if tokens
// start with one and go on after it.
func afterTitle(tokens, titles []string) ([]string, bool) {
	// The longest title wins: "Station 2087 - 03" is not episode 2087.
	for end := len(tokens) - 1; end > 0; end-- {
		if isOneOf(strings.Join(tokens[:end], " "), titles) {
			return tokens[end:], true
		}
	}
	return nil, false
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

// leadingNumber reads the episode number that tokens start with, and
// returns the tokens after it. A second number right after it makes it
// unclear which one is the episode ("2 - 05", "07.5"), so it is 0 then.
func leadingNumber(tokens []string) (n int, rest []string) {
	tokens = skipDash(tokens)
	if len(tokens) > 1 && (strings.EqualFold(tokens[0], "episode") || strings.EqualFold(tokens[0], "ep")) {
		tokens = tokens[1:]
	}
	if len(tokens) == 0 {
		return 0, nil
	}
	m := episodeNumber.FindStringSubmatch(strings.ToLower(tokens[0]))
	if m == nil {
		return 0, nil
	}
	rest = skipDash(tokens[1:])
	if len(rest) > 0 && bareNumber.MatchString(rest[0]) {
		return 0, nil
	}
	return atoi(m[1]), rest
}

func skipDash(tokens []string) []string {
	for len(tokens) > 0 && (tokens[0] == "-" || tokens[0] == "–") {
		tokens = tokens[1:]
	}
	return tokens
}

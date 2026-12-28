package release

import (
	"regexp"
)

var (
	// "Romaji | English", "Romaji / English"; a slash without spaces may
	// belong to a title.
	titleSeparator = regexp.MustCompile(`\s*[|｜]\s*|\s+/\s+`)
	// "Romaji (English)"; short ones are tags such as "(US)" or "(BD)".
	titleInParens = regexp.MustCompile(`\(([^()]{4,})\)`)
)

// OtherTitles returns what else a release may call its title when its name
// gives several, as those of Japanese shows often do:
// "[Group] Romaji - S01E01 [1080p] | English".
func (i Info) OtherTitles() []string {
	var titles []string
	for _, other := range i.others() {
		titles = append(titles, other.Title)
	}
	return titles
}

// others reads each part of the name that may be a title of its own.
func (i Info) others() []Info {
	var parts []string
	if split := titleSeparator.Split(i.Raw, -1); len(split) > 1 {
		parts = split
	}
	for _, m := range titleInParens.FindAllStringSubmatch(i.Raw, -1) {
		parts = append(parts, m[1])
	}
	var out []Info
	for _, part := range parts {
		if other := parseTitle(part); NormalizeTitle(other.Title) != "" {
			out = append(out, other)
		}
	}
	return out
}

// parseTitle reads a part of a release name. One that says nothing about
// the release is a title as it stands: "Moth-Girl" names no group "Girl".
func parseTitle(part string) Info {
	info := Parse(part)
	if !info.IsTV && info.Resolution == 0 && info.Source == SourceUnknown && info.Codec == "" {
		return Info{Raw: part, Title: withoutGroup(part)}
	}
	return info
}

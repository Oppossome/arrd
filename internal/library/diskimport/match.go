package diskimport

import (
	"context"
	"fmt"
	"regexp"
	"strconv"

	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/settings"
	"generic-arr-project/internal/release"
)

// tmdbTag is an id that other media managers put in folder names, such as
// "{tmdb-900001}" or "[tmdbid=900001]".
var tmdbTag = regexp.MustCompile(`(?i)[\[{(]tmdb(?:id)?[-=](\d+)[\]})]`)

// title is a TMDB title being compared with a name on disk.
type title struct {
	Match
	original string
}

// match finds the TMDB title of f. doubt says why it may be the wrong one,
// or why there is none.
func (s *Service) match(ctx context.Context, f found) (m *Match, doubt string, err error) {
	for _, name := range f.names {
		if tag := tmdbTag.FindStringSubmatch(name); tag != nil {
			if id, err := strconv.ParseInt(tag[1], 10, 64); err == nil {
				if m, err := s.byID(ctx, f.mediaType, id); err == nil {
					return m, "", nil
				}
				// A stale id: go by the name.
			}
		}
	}
	name, year := bestName(f.names, s.now().Year())
	if name == "" {
		return nil, "Nothing in the name looks like a title.", nil
	}
	titles, err := s.lookup(ctx, f.mediaType, name, year)
	if err != nil {
		return nil, "", err
	}
	if year > 0 && len(sameName(titles, name)) == 0 {
		// The year on disk may be wrong.
		anyYear, err := s.lookup(ctx, f.mediaType, name, 0)
		if err != nil {
			return nil, "", err
		}
		if len(sameName(anyYear, name)) > 0 || len(titles) == 0 {
			titles = anyYear
		}
	}
	m, doubt = choose(titles, name, year, f.mediaType)
	return m, doubt, nil
}

// bestName picks the title and year to search for: from the first name with
// both, else the first with a title.
func bestName(names []string, thisYear int) (name string, year int) {
	for _, n := range names {
		info := parseName(tmdbTag.ReplaceAllString(n, ""))
		if info.Year > thisYear+5 {
			// Part of the title, as in "Station 2087".
			info.Title, info.Year = fmt.Sprintf("%s %d", info.Title, info.Year), 0
		}
		if release.NormalizeTitle(info.Title) == "" {
			continue
		}
		if info.Year > 0 {
			return info.Title, info.Year
		}
		if name == "" {
			name = info.Title
		}
	}
	return name, 0
}

func sameName(titles []title, name string) []title {
	want := release.NormalizeTitle(name)
	var out []title
	for _, t := range titles {
		if release.NormalizeTitle(t.Title) == want || release.NormalizeTitle(t.original) == want {
			out = append(out, t)
		}
	}
	return out
}

func withinYears(titles []title, year, tolerance int) []title {
	var out []title
	for _, t := range titles {
		if t.Year >= year-tolerance && t.Year <= year+tolerance {
			out = append(out, t)
		}
	}
	return out
}

// choose picks the title a name and year (0 if unknown) refer to.
func choose(titles []title, name string, year int, mt settings.MediaType) (*Match, string) {
	noun := "movie"
	if mt == settings.MediaTV {
		noun = "show"
	}
	same := sameName(titles, name)
	if len(same) == 0 {
		if len(titles) == 0 {
			return nil, fmt.Sprintf("No %s has this name.", noun)
		}
		guess := titles[0]
		if near := withinYears(titles, year, 1); year > 0 && len(near) > 0 {
			guess = near[0]
		}
		return &guess.Match, "The name on disk is different."
	}
	if year == 0 {
		if len(same) > 1 {
			return &same[0].Match, fmt.Sprintf("The name has no year, and more than one %s has this title.", noun)
		}
		return &same[0].Match, ""
	}
	// Release years differ by one between countries.
	for tolerance := range 2 {
		switch near := withinYears(same, year, tolerance); {
		case len(near) == 1:
			return &near[0].Match, ""
		case len(near) > 1:
			return &near[0].Match, fmt.Sprintf("More than one %s has this title and year.", noun)
		}
	}
	return &same[0].Match, fmt.Sprintf("The name says %d, but this %s is from %d.", year, noun, same[0].Year)
}

// lookup searches TMDB for movies or shows by name.
func (s *Service) lookup(ctx context.Context, mt settings.MediaType, name string, year int) ([]title, error) {
	var out []title
	if mt == settings.MediaMovie {
		movies, err := s.media.LookupMovies(ctx, name, year, media.TitleFilter{})
		if err != nil {
			return nil, err
		}
		for _, m := range movies {
			out = append(out, title{original: m.OriginalTitle, Match: Match{
				TMDBID: m.TMDBID, Title: m.Title, Year: m.Year, PosterPath: m.PosterPath, BackdropPath: m.BackdropPath, LibraryID: m.LibraryID,
			}})
		}
		return out, nil
	}
	shows, err := s.media.LookupSeries(ctx, name, year, media.TitleFilter{})
	if err != nil {
		return nil, err
	}
	for _, m := range shows {
		out = append(out, title{original: m.OriginalTitle, Match: Match{
			TMDBID: m.TMDBID, Title: m.Title, Year: m.Year, PosterPath: m.PosterPath, BackdropPath: m.BackdropPath, LibraryID: m.LibraryID,
		}})
	}
	return out, nil
}

func (s *Service) byID(ctx context.Context, mt settings.MediaType, id int64) (*Match, error) {
	if mt == settings.MediaMovie {
		m, err := s.media.DiscoveredMovie(ctx, id)
		if err != nil {
			return nil, err
		}
		return &Match{TMDBID: m.TMDBID, Title: m.Title, Year: m.Year, PosterPath: m.PosterPath, BackdropPath: m.BackdropPath, LibraryID: m.LibraryID}, nil
	}
	m, err := s.media.DiscoveredSeries(ctx, id)
	if err != nil {
		return nil, err
	}
	return &Match{TMDBID: m.TMDBID, Title: m.Title, Year: m.Year, PosterPath: m.PosterPath, BackdropPath: m.BackdropPath, LibraryID: m.LibraryID}, nil
}

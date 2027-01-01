package requests

import (
	"context"
	"errors"

	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/library/media"
)

// state is what the library has of a movie or season.
type state struct {
	wanted    bool // arrd is looking for it
	available bool // downloaded
}

type seasonKey struct {
	Ref
	season int
}

// library is the library at one moment, by TMDB title.
type library struct {
	states map[seasonKey]state
	titles map[Ref]titleInfo
}

func (l library) state(ref Ref, season int) state { return l.states[seasonKey{ref, season}] }

func (s *Service) loadLibrary(ctx context.Context) (library, error) {
	movies, err := s.media.Movies(ctx)
	if err != nil {
		return library{}, err
	}
	series, err := s.media.SeriesList(ctx)
	if err != nil {
		return library{}, err
	}
	return libraryOf(movies, series), nil
}

func libraryOf(movies []media.Movie, series []media.Series) library {
	l := library{states: map[seasonKey]state{}, titles: map[Ref]titleInfo{}}
	for _, m := range movies {
		ref := Ref{Movie, m.TMDBID}
		l.titles[ref] = titleInfo{title: m.Title, year: m.Year, posterPath: m.PosterPath}
		l.states[seasonKey{ref, movieSeason}] = state{wanted: m.Monitored, available: m.FilePath != nil}
	}
	for _, sr := range series {
		ref := Ref{TV, sr.TMDBID}
		info := titleInfo{title: sr.Title, year: sr.Year, posterPath: sr.PosterPath}
		for _, st := range sr.Seasons {
			info.seasons = append(info.seasons, st.Number)
			l.states[seasonKey{ref, st.Number}] = state{wanted: sr.Requested(st), available: st.AllDownloaded()}
		}
		l.titles[ref] = info
	}
	return l
}

// describe finds a title in the library, or else on TMDB.
func (s *Service) describe(ctx context.Context, lib library, ref Ref) (titleInfo, error) {
	if info, found := lib.titles[ref]; found {
		return info, nil
	}
	return s.tmdbInfo(ctx, ref)
}

func (s *Service) tmdbInfo(ctx context.Context, ref Ref) (titleInfo, error) {
	if ref.MediaType == Movie {
		m, err := s.media.TMDBMovie(ctx, ref.TMDBID)
		if errors.Is(err, apperr.ErrNotFound) {
			return titleInfo{}, apperr.Invalid("tmdb_id", "no movie with TMDB id %d", ref.TMDBID)
		}
		if err != nil {
			return titleInfo{}, err
		}
		return titleInfo{title: m.Title, year: m.Year, posterPath: media.OptString(m.PosterPath)}, nil
	}
	sr, err := s.media.TMDBSeries(ctx, ref.TMDBID)
	if err != nil {
		return titleInfo{}, err
	}
	info := titleInfo{title: sr.Title, year: sr.Year, posterPath: media.OptString(sr.PosterPath)}
	for _, st := range sr.Seasons {
		info.seasons = append(info.seasons, st.Number)
	}
	return info, nil
}

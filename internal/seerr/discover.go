package seerr

import (
	"net/http"
	"net/url"
	"strings"
)

func (h *handlers) routeDiscover(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/settings/discover", h.fixed(discoverRows()))
	mux.HandleFunc("GET /api/v1/discover/trending", h.serve(h.trending))

	for _, l := range []struct{ path, kind, companyPath, companyParam string }{
		{"movies", typeMovie, "studio", "with_companies"},
		{"tv", typeTV, "network", "with_networks"},
	} {
		base := "GET /api/v1/discover/" + l.path
		mux.HandleFunc(base, h.serve(func(r *http.Request) (response, error) {
			return h.discover(r, l.kind, discoverParams(r.URL.Query(), l.kind))
		}))
		mux.HandleFunc(base+"/upcoming", h.serve(func(r *http.Request) (response, error) {
			return h.discover(r, l.kind, url.Values{releaseDateParam(l.kind) + ".gte": {h.svc.Media.Today()}})
		}))
		for path, param := range map[string]string{
			"genre": "with_genres", "language": "with_original_language", l.companyPath: l.companyParam,
		} {
			mux.HandleFunc(base+"/"+path+"/{value}", h.serve(func(r *http.Request) (response, error) {
				return h.discover(r, l.kind, url.Values{param: {r.PathValue("value")}})
			}))
		}
		mux.HandleFunc("GET /api/v1/genres/"+l.kind, h.serve(func(r *http.Request) (response, error) {
			genres, err := h.genres(r, l.kind)
			return response{body: genres}, err
		}))
		mux.HandleFunc("GET /api/v1/discover/genreslider/"+l.kind, h.serve(func(r *http.Request) (response, error) {
			genres, err := h.genres(r, l.kind)
			for _, g := range genres {
				// Seerr looks up art with one search per genre; without it
				// clients show the name alone.
				g["backdrops"] = []string{}
			}
			return response{body: genres}, err
		}))
	}
}

// discoverRows are the rows of Seerr's Discover page that arrd can fill, by
// their number in Seerr's DiscoverSliderType.
func discoverRows() []object {
	const (
		recentlyAdded  = 1
		recentRequests = 2
		trending       = 4
		popularMovies  = 5
		movieGenres    = 6
		upcomingMovies = 7
		studios        = 8
		popularTV      = 9
		tvGenres       = 10
		upcomingTV     = 11
		networks       = 12
	)
	rows := []object{}
	for i, kind := range []int{
		recentlyAdded, recentRequests, trending, popularMovies, movieGenres, upcomingMovies,
		studios, popularTV, tvGenres, upcomingTV, networks,
	} {
		rows = append(rows, object{
			"id": i + 1, "type": kind, "order": i, "isBuiltIn": true, "enabled": true, "title": nil, "data": nil,
		})
	}
	return rows
}

func (h *handlers) discover(r *http.Request, kind string, params url.Values) (response, error) {
	if params.Get("sort_by") == "" {
		params.Set("sort_by", "popularity.desc")
	}
	params.Set("include_adult", "false")
	return h.titleList(r, "/discover/"+kind, kind, params)
}

// discoverFilters are TMDB's names for Seerr's discover filters. "language" is
// the original language here, unlike elsewhere.
var discoverFilters = map[string]string{
	"sortBy": "sort_by", "genre": "with_genres", "language": "with_original_language",
	"studio": "with_companies", "network": "with_networks", "status": "with_status",
	"keywords": "with_keywords", "excludeKeywords": "without_keywords",
	"withRuntimeGte": "with_runtime.gte", "withRuntimeLte": "with_runtime.lte",
	"voteAverageGte": "vote_average.gte", "voteAverageLte": "vote_average.lte",
	"voteCountGte": "vote_count.gte", "voteCountLte": "vote_count.lte",
	"watchProviders": "with_watch_providers", "watchRegion": "watch_region",
	"certification": "certification", "certificationCountry": "certification_country",
	"certificationGte": "certification.gte", "certificationLte": "certification.lte",
}

// releaseDateParam is what TMDB calls the first release of a kind of title.
func releaseDateParam(kind string) string {
	if kind == typeTV {
		return "first_air_date"
	}
	return "primary_release_date"
}

func discoverParams(q url.Values, kind string) url.Values {
	params := url.Values{}
	for name, param := range discoverFilters {
		if v := q.Get(name); v != "" && (name != "language" || v != "all") {
			params.Set(param, v)
		}
	}
	dates := "primaryReleaseDate"
	if kind == typeTV {
		dates = "firstAirDate"
	}
	for _, bound := range []string{"Gte", "Lte"} {
		if v := q.Get(dates + bound); v != "" {
			day, _, _ := strings.Cut(v, "T") // clients may send a full timestamp
			params.Set(releaseDateParam(kind)+"."+strings.ToLower(bound), day)
		}
	}
	return params
}

func (h *handlers) trending(r *http.Request) (response, error) {
	kind, window := "all", "day"
	if k := r.URL.Query().Get("mediaType"); k == typeMovie || k == typeTV {
		kind = k
	}
	if r.URL.Query().Get("timeWindow") == "week" {
		window = "week"
	}
	return h.titleList(r, "/trending/"+kind+"/"+window, kind, displayLanguage(r))
}

func (h *handlers) genres(r *http.Request, kind string) ([]object, error) {
	raw, err := h.svc.TMDB.Raw(r.Context(), "/genre/"+kind+"/list", displayLanguage(r))
	if err != nil {
		return nil, err
	}
	return objects(raw, "genres"), nil
}

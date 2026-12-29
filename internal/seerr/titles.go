package seerr

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"generic-arr-project/internal/library/apperr"
)

// titleExtras are what TMDB adds to a title's details, as Seerr asks for it.
var titleExtras = map[string]string{
	typeMovie: "credits,external_ids,videos,keywords,release_dates,watch/providers",
	typeTV:    "aggregate_credits,credits,external_ids,keywords,videos,content_ratings,watch/providers",
}

func (h *handlers) routeTitles(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/search", h.serve(h.search))
	for _, kind := range []string{typeMovie, typeTV} {
		mux.HandleFunc("GET /api/v1/"+kind+"/{id}", h.serve(func(r *http.Request) (response, error) {
			return h.titleDetails(r, kind)
		}))
		for _, list := range []string{"recommendations", "similar"} {
			mux.HandleFunc("GET /api/v1/"+kind+"/{id}/"+list, h.serve(func(r *http.Request) (response, error) {
				id, err := pathID(r, "id")
				if err != nil {
					return response{}, err
				}
				return h.titleList(r, tmdbPath(kind, id)+"/"+list, kind, displayLanguage(r))
			}))
		}
	}
	mux.HandleFunc("GET /api/v1/tv/{id}/season/{season}", h.serve(h.seasonDetails))
	mux.HandleFunc("GET /api/v1/person/{id}", h.serve(h.person))
	mux.HandleFunc("GET /api/v1/person/{id}/combined_credits", h.serve(h.personCredits))
	mux.HandleFunc("GET /api/v1/collection/{id}", h.serve(h.collection))
}

func tmdbPath(kind string, id int64) string {
	return "/" + kind + "/" + strconv.FormatInt(id, 10)
}

var languageTag = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)

// displayLanguage are the TMDB parameters for the language r asks for.
func displayLanguage(r *http.Request) url.Values {
	params := url.Values{}
	if lang := r.URL.Query().Get("language"); languageTag.MatchString(lang) {
		params.Set("language", lang)
	}
	return params
}

// titlePage is Seerr's envelope for TMDB's lists.
type titlePage struct {
	Page         int64    `json:"page"`
	TotalPages   int64    `json:"totalPages"`
	TotalResults int64    `json:"totalResults"`
	Results      []object `json:"results"`
}

// titleList answers with the page of a TMDB list that r asks for.
func (h *handlers) titleList(r *http.Request, path, kind string, params url.Values) (response, error) {
	n, err := queryInt(r, "page", 1, 1)
	if err != nil {
		return response{}, err
	}
	params.Set("page", strconv.Itoa(n))
	raw, err := h.svc.TMDB.Raw(r.Context(), path, params)
	if err != nil {
		return response{}, err
	}
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	return ok(titlePage{
		Page: number(raw, "page"), TotalPages: number(raw, "total_pages"), TotalResults: number(raw, "total_results"),
		Results: c.results(objects(raw, "results"), kind),
	})
}

// Searches for an id instead of a title.
var (
	tmdbQuery     = regexp.MustCompile(`(?i)\btmdb:(\d{1,18})`)
	externalQuery = regexp.MustCompile(`(?i)\b(?:(imdb):((?:tt|nm)\d+)|(tvdb):(\d+))`)
)

func (h *handlers) search(r *http.Request) (response, error) {
	query := r.URL.Query().Get("query")
	// Home Assistant's client escapes the query twice.
	if plain, err := url.PathUnescape(query); err == nil {
		query = plain
	}
	if query == "" {
		return response{}, fail(http.StatusBadRequest, "query is required")
	}
	if m := tmdbQuery.FindStringSubmatch(query); m != nil {
		return h.searchTMDBID(r, m[1])
	}
	if m := externalQuery.FindStringSubmatch(query); m != nil {
		return h.searchExternalID(r, m[1]+m[3], m[2]+m[4])
	}
	params := displayLanguage(r)
	params.Set("query", query)
	params.Set("include_adult", "false")
	return h.titleList(r, "/search/multi", "", params)
}

// searchTMDBID finds the movie, the series and the person with a TMDB id.
func (h *handlers) searchTMDBID(r *http.Request, id string) (response, error) {
	var found []object
	for _, kind := range []string{typeMovie, typeTV, "person"} {
		raw, err := h.svc.TMDB.Raw(r.Context(), "/"+kind+"/"+id, displayLanguage(r))
		if errors.Is(err, apperr.ErrNotFound) {
			continue
		}
		if err != nil {
			return response{}, err
		}
		found = append(found, listEntry(raw, kind))
	}
	return h.onePage(r.Context(), found)
}

// searchExternalID finds titles by their id on another site ("imdb", "tvdb").
func (h *handlers) searchExternalID(r *http.Request, site, id string) (response, error) {
	params := displayLanguage(r)
	params.Set("external_source", strings.ToLower(site)+"_id")
	raw, err := h.svc.TMDB.Raw(r.Context(), "/find/"+id, params)
	if err != nil {
		return response{}, err
	}
	var found []object
	for _, kind := range []string{typeMovie, typeTV, "person"} {
		for _, item := range objects(raw, kind+"_results") {
			item["media_type"] = kind
			found = append(found, item)
		}
	}
	return h.onePage(r.Context(), found)
}

func (h *handlers) onePage(ctx context.Context, raw []object) (response, error) {
	c, err := h.loadCatalog(ctx)
	if err != nil {
		return response{}, err
	}
	return ok(titlePage{Page: 1, TotalPages: 1, TotalResults: int64(len(raw)), Results: c.results(raw, "")})
}

// fetch reads the TMDB item that r names by its id, or the part of it at
// suffix. extras are parts to add to the answer; "" for none.
func (h *handlers) fetch(r *http.Request, kind, suffix, extras string) (object, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	params := displayLanguage(r)
	if extras != "" {
		params.Set("append_to_response", extras)
	}
	return h.svc.TMDB.Raw(r.Context(), tmdbPath(kind, id)+suffix, params)
}

func (h *handlers) titleDetails(r *http.Request, kind string) (response, error) {
	raw, err := h.fetch(r, kind, "", titleExtras[kind])
	if err != nil {
		return response{}, err
	}
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	return ok(c.details(raw, kind))
}

func (h *handlers) seasonDetails(r *http.Request) (response, error) {
	number, err := strconv.ParseUint(r.PathValue("season"), 10, 31)
	if err != nil {
		return response{}, fail(http.StatusNotFound, "%q is not a season", r.PathValue("season"))
	}
	raw, err := h.fetch(r, typeTV, "/season/"+strconv.FormatUint(number, 10), "external_ids")
	if err != nil {
		return response{}, err
	}
	return ok(camelObject(raw))
}

func (h *handlers) person(r *http.Request) (response, error) {
	raw, err := h.fetch(r, "person", "", "")
	if err != nil {
		return response{}, err
	}
	return ok(camelObject(raw))
}

func (h *handlers) personCredits(r *http.Request) (response, error) {
	raw, err := h.fetch(r, "person", "/combined_credits", "")
	if err != nil {
		return response{}, err
	}
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	return ok(object{
		"id": raw["id"], "cast": c.results(objects(raw, "cast"), ""), "crew": c.results(objects(raw, "crew"), ""),
	})
}

func (h *handlers) collection(r *http.Request) (response, error) {
	raw, err := h.fetch(r, "collection", "", "")
	if err != nil {
		return response{}, err
	}
	c, err := h.loadCatalog(r.Context())
	if err != nil {
		return response{}, err
	}
	parts := objects(raw, "parts")
	slices.SortStableFunc(parts, byReleaseDate)
	out := camelObject(raw)
	out["parts"] = c.results(parts, typeMovie)
	return ok(out)
}

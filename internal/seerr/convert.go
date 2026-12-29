package seerr

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// Seerr's titles are TMDB's with camel-case names and a few parts rearranged,
// so they are converted as generic JSON: that passes on every field TMDB has,
// where typed structs would have to list them all twice.

type object = map[string]any

// camelCase converts the names of v's fields, at any depth.
func camelCase(v any) any {
	switch v := v.(type) {
	case object:
		return camelObject(v)
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = camelCase(item)
		}
		return out
	}
	return v
}

func camelObject(o object) object {
	out := make(object, len(o))
	for k, v := range o {
		out[camelName(k)] = camelCase(v)
	}
	return out
}

// camelName converts "poster_path" to "posterPath". Seerr keeps TMDB's
// "iso_639_1" and "iso_3166_1".
func camelName(name string) string {
	if strings.HasPrefix(name, "iso_") {
		return name
	}
	parts := strings.Split(name, "_")
	for i, p := range parts[1:] {
		if p != "" {
			parts[i+1] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}

// child is the object in field name of o; empty if there is none.
func child(o object, name string) object {
	c, _ := o[name].(object)
	return c
}

// objects are the objects in list field name of o.
func objects(o object, name string) []object {
	list, _ := o[name].([]any)
	out := make([]object, 0, len(list))
	for _, item := range list {
		if obj, isObject := item.(object); isObject {
			out = append(out, obj)
		}
	}
	return out
}

func text(o object, name string) string {
	s, _ := o[name].(string)
	return s
}

func number(o object, name string) int64 {
	n, _ := o[name].(float64)
	return int64(n)
}

// result converts an entry of a TMDB list. kind is its media type where TMDB
// leaves it out.
func (c *catalog) result(raw object, kind string) object {
	if t := text(raw, "media_type"); t != "" {
		kind = t
	}
	out := camelObject(raw)
	out["mediaType"] = kind
	if m := c.mediaInfo(titleKey{kind, number(raw, "id")}); m != nil {
		out["mediaInfo"] = m
	}
	return out
}

func (c *catalog) results(raw []object, kind string) []object {
	out := make([]object, len(raw))
	for i, item := range raw {
		out[i] = c.result(item, kind)
	}
	return out
}

// detailParts are the fields of TMDB's title details that Seerr rearranges.
var detailParts = []string{
	"videos", "keywords", "watch/providers", "release_dates", "content_ratings", "belongs_to_collection", "aggregate_credits",
}

// details converts TMDB's details of a movie or series.
func (c *catalog) details(raw object, kind string) object {
	plain := maps.Clone(raw)
	for _, name := range detailParts {
		delete(plain, name)
	}
	out := camelObject(plain)
	out["relatedVideos"] = relatedVideos(child(raw, "videos"))
	out["watchProviders"] = watchProviders(child(child(raw, "watch/providers"), "results"))
	credits := child(raw, "credits")
	cast, crew := camelObjects(objects(credits, "cast")), camelObjects(objects(credits, "crew"))
	keywords := objects(child(raw, "keywords"), "keywords")
	if kind == typeTV {
		keywords = objects(child(raw, "keywords"), "results")
		out["contentRatings"] = raw["content_ratings"]
		if all := objects(child(raw, "aggregate_credits"), "cast"); len(all) > 0 {
			cast = aggregateCast(all)
		}
	} else {
		out["releases"] = raw["release_dates"]
		if coll := child(raw, "belongs_to_collection"); coll != nil {
			out["collection"] = camelObject(coll)
		}
	}
	out["keywords"] = keywords
	out["credits"] = object{"cast": cast, "crew": crew}
	if m := c.mediaInfo(titleKey{kind, number(raw, "id")}); m != nil {
		out["mediaInfo"] = m
	}
	return out
}

func camelObjects(list []object) []object {
	out := make([]object, len(list))
	for i, o := range list {
		out[i] = camelObject(o)
	}
	return out
}

func relatedVideos(videos object) []object {
	out := camelObjects(objects(videos, "results"))
	for _, v := range out {
		if text(v, "site") == "YouTube" {
			v["url"] = "https://www.youtube.com/watch?v=" + text(v, "key")
		}
	}
	return out
}

// aggregateCast gives each member of a series' cast their main role.
func aggregateCast(cast []object) []object {
	out := make([]object, len(cast))
	for i, person := range cast {
		p := camelObject(person)
		if roles := objects(person, "roles"); len(roles) > 0 {
			p["character"], p["creditId"] = roles[0]["character"], roles[0]["credit_id"]
		}
		delete(p, "roles")
		out[i] = p
	}
	return out
}

// watchProviders turns TMDB's providers by country into a list.
func watchProviders(byCountry object) []object {
	out := []object{}
	for _, country := range slices.Sorted(maps.Keys(byCountry)) {
		p := child(byCountry, country)
		out = append(out, object{
			"iso_3166_1": country, "link": p["link"], "buy": providers(p, "buy"), "flatrate": providers(p, "flatrate"),
		})
	}
	return out
}

func providers(o object, name string) []object {
	list := objects(o, name)
	out := make([]object, len(list))
	for i, p := range list {
		out[i] = object{
			"displayPriority": p["display_priority"], "logoPath": p["logo_path"],
			"id": p["provider_id"], "name": p["provider_name"],
		}
	}
	return out
}

// listEntry reduces TMDB's title details, fetched without extras, to what its
// lists contain.
func listEntry(details object, kind string) object {
	out := maps.Clone(details)
	delete(out, "seasons")
	delete(out, "belongs_to_collection")
	ids := []any{}
	for _, g := range objects(details, "genres") {
		ids = append(ids, g["id"])
	}
	out["genre_ids"], out["media_type"] = ids, kind
	return out
}

func byReleaseDate(a, b object) int {
	return cmp.Compare(text(a, "release_date"), text(b, "release_date"))
}

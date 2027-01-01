package seerr

import (
	"cmp"
	"slices"

	"generic-arr-project/internal/library/auth"
	"generic-arr-project/internal/library/requests"
)

// ticketIDBase keeps the ids of requests that wait or were declined, and of
// titles not in the library, apart from those of the library's titles.
const ticketIDBase = 1_000_000_000

// request is a request as Seerr lists it. One that is approved stands for
// its title in the library and shares its id. One that is pending or
// declined is one user's.
type request struct {
	id        int64
	by        person
	status    int
	createdAt string
	title     *title
	// requesters are everyone it counts for.
	requesters []int64
	seasons    []seasonJSON
}

// setStatus changes the status of r and of its seasons.
func (r *request) setStatus(status int) {
	r.status = status
	for i := range r.seasons {
		r.seasons[i].Status = status
	}
}

// person is who made a request.
type person struct {
	id   int64
	name string
	perm int
}

func personOf(u auth.User) person {
	p := person{id: u.ID, name: u.Username, perm: permissionAdmin}
	if !u.IsAdmin() {
		p.perm = permissionRequest
		if u.AutoApprove {
			p.perm |= permissionAutoApprove
		}
	}
	return p
}

func keyOf(ref requests.Ref) titleKey { return titleKey{ref.MediaType, ref.TMDBID} }

// addUndecided adds the titles and seasons that wait for approval.
func addUndecided(titles []title, rows []requests.Row) []title {
	index := map[titleKey]int{}
	for i, t := range titles {
		index[t.key] = i
	}
	for _, row := range rows {
		if row.Status != requests.Pending && row.Status != requests.Declined {
			continue
		}
		key := keyOf(row.Ref)
		i, found := index[key]
		if !found {
			i = len(titles)
			index[key] = i
			titles = append(titles, title{id: ticketIDBase + row.ID, key: key, addedAt: row.CreatedAt, status: mediaUnknown})
		}
		if row.Status == requests.Pending {
			titles[i].markPending(row.Season)
		}
	}
	return titles
}

func (t *title) markPending(number int) {
	if t.status == mediaUnknown {
		t.status = mediaPending
	}
	if t.key.kind != typeTV {
		return
	}
	i := slices.IndexFunc(t.seasons, func(s season) bool { return s.number == number })
	if i < 0 {
		t.seasons = append(t.seasons, season{number: number, status: mediaPending})
		slices.SortFunc(t.seasons, func(a, b season) int { return a.number - b.number })
	} else if t.seasons[i].status == mediaUnknown {
		t.seasons[i].status = mediaPending
	}
}

// listRequests builds the requests viewer may see, newest first. rows are
// oldest first; admin is who titles that nobody asked for are credited to.
func (c *catalog) listRequests(admin auth.User, users []auth.User, rows []requests.Row) []request {
	viewer := c.viewer
	people := map[int64]person{}
	for _, u := range users {
		people[u.ID] = personOf(u)
	}
	type ticket struct {
		user   int64
		key    titleKey
		status requests.Status
	}
	tickets := map[ticket]int{}
	askers := map[titleKey][]int64{}
	out := []request{}
	for _, row := range rows {
		key := keyOf(row.Ref)
		var status int
		switch row.Status {
		case requests.Pending:
			status = requestPending
		case requests.Declined:
			status = requestDeclined
		default:
			if !slices.Contains(askers[key], row.UserID) {
				askers[key] = append(askers[key], row.UserID)
			}
			continue
		}
		k := ticket{row.UserID, key, row.Status}
		i, found := tickets[k]
		if !found {
			i = len(out)
			tickets[k] = i
			out = append(out, request{
				id: ticketIDBase + row.ID, by: people[row.UserID], status: status, createdAt: row.CreatedAt,
				title: c.byKey[key], requesters: []int64{row.UserID}, seasons: []seasonJSON{},
			})
		}
		if key.kind == typeTV {
			out[i].seasons = append(out[i].seasons, out[i].title.seasonJSON(row.Season, status))
		}
	}
	for i := range c.titles {
		t := &c.titles[i]
		if !t.requested {
			continue
		}
		ids := askers[t.key]
		if len(ids) == 0 {
			ids = []int64{admin.ID}
		}
		by := ids[0]
		if slices.Contains(ids, viewer.ID) {
			by = viewer.ID
		}
		out = append(out, request{
			id: t.id, by: people[by], status: t.requestStatus(), createdAt: t.addedAt, title: t,
			requesters: ids, seasons: t.requestedSeasons(),
		})
	}
	if !viewer.IsAdmin() {
		out = slices.DeleteFunc(out, func(r request) bool { return !slices.Contains(r.requesters, viewer.ID) })
	}
	slices.SortFunc(out, func(a, b request) int {
		return cmp.Or(cmp.Compare(b.createdAt, a.createdAt), cmp.Compare(b.id, a.id))
	})
	return out
}

func (c *catalog) setRequests(list []request) {
	c.requests = list
	c.counts = map[int64]int{}
	for _, r := range list {
		for _, id := range r.requesters {
			c.counts[id]++
		}
	}
}

// requestedBy is how many requests count for a user.
func (c *catalog) requestedBy(id int64) int { return c.counts[id] }

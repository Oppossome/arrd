package seerr

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"generic-arr-project/internal/library/acquire"
	"generic-arr-project/internal/library/auth"
	"generic-arr-project/internal/library/media"
	"generic-arr-project/internal/library/settings"
)

// Media types.
const (
	typeMovie = "movie"
	typeTV    = "tv"
)

// Media statuses.
const (
	mediaUnknown            = 1
	mediaPending            = 2
	mediaProcessing         = 3
	mediaPartiallyAvailable = 4
	mediaAvailable          = 5
)

// Request statuses.
const (
	requestPending   = 1
	requestApproved  = 2
	requestDeclined  = 3
	requestCompleted = 5
)

type titleKey struct {
	kind   string
	tmdbID int64
}

// title is a movie or series in the library as Seerr sees it.
type title struct {
	id         int64 // as media and as a request; see seerrID
	libraryID  int64
	key        titleKey
	tvdbID     *int64
	imdbID     *string
	addedAt    string
	rootFolder string
	status     int
	requested  bool
	seasons    []season // TV only
	downloads  []downloadStatus
}

type season struct {
	number    int
	status    int
	requested bool
}

// seerrID gives movies and series ids from one sequence, as Seerr has.
func seerrID(kind string, libraryID int64) int64 {
	if kind == typeTV {
		return libraryID*2 + 1
	}
	return libraryID * 2
}

// catalog is the library at the time of one API request, newest title first.
type catalog struct {
	titles []title
	byKey  map[titleKey]*title
	// requests are those the caller may see.
	requests []request
	// viewer is the caller.
	viewer auth.User
	// users are every account.
	users []auth.User
	// counts is how many of requests count for each user.
	counts map[int64]int
}

// loadCatalog is the catalog as the caller sees it.
func (h *handlers) loadCatalog(ctx context.Context) (*catalog, error) {
	viewer, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errors.New("seerr: no user in context")
	}
	return h.catalogFor(ctx, viewer)
}

func (h *handlers) catalogFor(ctx context.Context, viewer auth.User) (*catalog, error) {
	movies, err := h.svc.Media.Movies(ctx)
	if err != nil {
		return nil, err
	}
	series, err := h.svc.Media.SeriesList(ctx)
	if err != nil {
		return nil, err
	}
	active, err := h.svc.Acquire.ActiveDownloads(ctx)
	if err != nil {
		return nil, err
	}
	folders, err := h.rootFolderPaths(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := h.svc.Requests.RowsIn(ctx, movies, series)
	if err != nil {
		return nil, err
	}
	users, err := h.svc.Auth.Users(ctx)
	if err != nil {
		return nil, err
	}
	// Users are oldest first.
	first := slices.IndexFunc(users, auth.User.IsAdmin)
	if first < 0 {
		return nil, errors.New("seerr: there is no admin account")
	}

	titles := make([]title, 0, len(movies)+len(series))
	for _, m := range movies {
		t := movieTitle(m)
		t.rootFolder = folders[m.RootFolderID]
		titles = append(titles, t)
	}
	for _, s := range series {
		t := seriesTitle(s)
		t.rootFolder = folders[s.RootFolderID]
		titles = append(titles, t)
	}
	titles = addUndecided(titles, rows)
	slices.SortFunc(titles, func(a, b title) int {
		return cmp.Or(cmp.Compare(b.addedAt, a.addedAt), cmp.Compare(b.id, a.id))
	})
	c := newCatalog(titles, active)
	c.viewer = viewer
	c.users = users
	c.setRequests(c.listRequests(users[first], users, rows))
	return c, nil
}

func (h *handlers) rootFolderPaths(ctx context.Context) (map[int64]string, error) {
	paths := map[int64]string{}
	for _, mt := range []settings.MediaType{settings.MediaMovie, settings.MediaTV} {
		folders, err := h.svc.Settings.RootFolders(ctx, mt)
		if err != nil {
			return nil, err
		}
		for _, f := range folders {
			paths[f.ID] = f.Path
		}
	}
	return paths, nil
}

func newCatalog(titles []title, active []acquire.ActiveDownload) *catalog {
	c := &catalog{titles: titles, byKey: make(map[titleKey]*title, len(titles))}
	byID := make(map[int64]*title, len(titles))
	for i := range c.titles {
		t := &c.titles[i]
		c.byKey[t.key] = t
		byID[t.id] = t
	}
	for _, d := range active {
		var id int64
		switch {
		case d.MovieID != nil:
			id = seerrID(typeMovie, *d.MovieID)
		case d.SeriesID != nil:
			id = seerrID(typeTV, *d.SeriesID)
		}
		if t := byID[id]; t != nil {
			t.downloads = append(t.downloads, downloadStatusOf(d, t.key.kind, t.libraryID))
		}
	}
	return c
}

func movieTitle(m media.Movie) title {
	t := title{
		id: seerrID(typeMovie, m.ID), libraryID: m.ID, key: titleKey{typeMovie, m.TMDBID},
		imdbID: m.IMDBID, addedAt: m.AddedAt, status: mediaProcessing, requested: m.Monitored,
	}
	switch m.Status {
	case media.MovieDownloaded:
		t.status = mediaAvailable
	case media.MovieUnmonitored:
		t.status = mediaUnknown
	}
	return t
}

func seriesTitle(s media.Series) title {
	t := title{
		id: seerrID(typeTV, s.ID), libraryID: s.ID, key: titleKey{typeTV, s.TMDBID},
		tvdbID: s.TVDBID, imdbID: s.IMDBID, addedAt: s.AddedAt, status: mediaUnknown,
	}
	regular, complete, downloaded := 0, 0, false
	for _, st := range s.Seasons {
		se := season{number: st.Number, status: mediaUnknown, requested: s.Requested(st)}
		switch {
		case st.AllDownloaded():
			se.status = mediaAvailable
		case st.Downloaded > 0:
			se.status = mediaPartiallyAvailable
		case se.requested:
			se.status = mediaProcessing
		}
		t.seasons = append(t.seasons, se)
		t.requested = t.requested || se.requested
		downloaded = downloaded || st.Downloaded > 0
		if st.Number != 0 { // specials don't make a series incomplete
			regular++
			if se.status == mediaAvailable {
				complete++
			}
		}
	}
	switch {
	case regular > 0 && complete == regular:
		t.status = mediaAvailable
	case downloaded:
		t.status = mediaPartiallyAvailable
	case t.requested:
		t.status = mediaProcessing
	}
	return t
}

// known reports whether t is requested or has files. Other titles in the
// library were only looked at, and Seerr would not have them as media.
func (t title) known() bool { return t.status != mediaUnknown }

// media lists the titles that Seerr would know.
func (c *catalog) media() []title { return c.where(title.known) }

func (c *catalog) where(keep func(title) bool) []title {
	out := []title{}
	for _, t := range c.titles {
		if keep(t) {
			out = append(out, t)
		}
	}
	return out
}

// mediaInfo describes a TMDB title for embedding in it; nil if Seerr would
// not know it.
func (c *catalog) mediaInfo(key titleKey) *mediaJSON {
	t := c.byKey[key]
	if t == nil || !t.known() {
		return nil
	}
	m := t.mediaJSON()
	m.Requests = []requestJSON{}
	for _, r := range c.requests {
		if r.title.key == key {
			m.Requests = append(m.Requests, c.requestJSON(r, nil))
		}
	}
	return m
}

// requestStatusOf is the status of a request for media with a status.
func requestStatusOf(mediaStatus int) int {
	if mediaStatus == mediaAvailable {
		return requestCompleted
	}
	return requestApproved
}

func (t title) requestStatus() int {
	if t.key.kind == typeMovie {
		return requestStatusOf(t.status)
	}
	for _, s := range t.seasons {
		if s.requested && s.status != mediaAvailable {
			return requestApproved
		}
	}
	return requestCompleted
}

// mediaJSON is Seerr's Media.
type mediaJSON struct {
	ID                int64            `json:"id"`
	MediaType         string           `json:"mediaType"`
	TMDBID            int64            `json:"tmdbId"`
	TVDBID            *int64           `json:"tvdbId"`
	IMDBID            *string          `json:"imdbId"`
	Status            int              `json:"status"`
	Status4K          int              `json:"status4k"`
	CreatedAt         string           `json:"createdAt"`
	UpdatedAt         string           `json:"updatedAt"`
	LastSeasonChange  string           `json:"lastSeasonChange"`
	MediaAddedAt      *string          `json:"mediaAddedAt"`
	ServiceID         int              `json:"serviceId"`
	ExternalServiceID int64            `json:"externalServiceId"`
	DownloadStatus    []downloadStatus `json:"downloadStatus"`
	DownloadStatus4K  []downloadStatus `json:"downloadStatus4k"`
	Seasons           []seasonJSON     `json:"seasons"`
	Issues            []any            `json:"issues"`
	// Requests is nil, and left out, where the media is itself part of a request.
	Requests []requestJSON `json:"requests,omitzero"`
}

type seasonJSON struct {
	ID           int64  `json:"id"`
	SeasonNumber int    `json:"seasonNumber"`
	Status       int    `json:"status"`
	Status4K     int    `json:"status4k"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

// seasonID is unique among all titles' seasons.
func (t title) seasonID(number int) int64 { return t.id*1000 + int64(number) }

func (t title) mediaJSON() *mediaJSON {
	m := &mediaJSON{
		ID: t.id, MediaType: t.key.kind, TMDBID: t.key.tmdbID, TVDBID: t.tvdbID, IMDBID: t.imdbID,
		Status: t.status, Status4K: mediaUnknown,
		CreatedAt: t.addedAt, UpdatedAt: t.addedAt, LastSeasonChange: t.addedAt,
		ServiceID: serverID, ExternalServiceID: t.libraryID,
		DownloadStatus: append([]downloadStatus{}, t.downloads...), DownloadStatus4K: []downloadStatus{},
		Seasons: []seasonJSON{}, Issues: []any{},
	}
	if t.hasFiles() {
		m.MediaAddedAt = &t.addedAt
	}
	for _, s := range t.seasons {
		m.Seasons = append(m.Seasons, t.seasonJSON(s.number, s.status))
	}
	return m
}

func (t title) seasonJSON(number, status int) seasonJSON {
	return seasonJSON{
		ID: t.seasonID(number), SeasonNumber: number, Status: status, Status4K: mediaUnknown,
		CreatedAt: t.addedAt, UpdatedAt: t.addedAt,
	}
}

func (t title) hasFiles() bool {
	return t.status == mediaAvailable || t.status == mediaPartiallyAvailable
}

// requestJSON is Seerr's MediaRequest.
type requestJSON struct {
	ID            int64        `json:"id"`
	Status        int          `json:"status"`
	Type          string       `json:"type"`
	Is4K          bool         `json:"is4k"`
	IsAutoRequest bool         `json:"isAutoRequest"`
	CreatedAt     string       `json:"createdAt"`
	UpdatedAt     string       `json:"updatedAt"`
	RequestedBy   user         `json:"requestedBy"`
	ModifiedBy    user         `json:"modifiedBy"`
	Media         *mediaJSON   `json:"media,omitempty"`
	Seasons       []seasonJSON `json:"seasons"`
	SeasonCount   int          `json:"seasonCount"`
	ServerID      int          `json:"serverId"`
	ProfileID     int          `json:"profileId"`
	ProfileName   string       `json:"profileName"`
	RootFolder    string       `json:"rootFolder"`
	Tags          []int        `json:"tags"`
	CanRemove     bool         `json:"canRemove"`
}

// requestedSeasons are the seasons of t that are being looked for.
func (t title) requestedSeasons() []seasonJSON {
	out := []seasonJSON{}
	for _, s := range t.seasons {
		if s.requested {
			out = append(out, t.seasonJSON(s.number, requestStatusOf(s.status)))
		}
	}
	return out
}

// requestJSON describes r. m is nil where the request is itself part of its
// media.
func (c *catalog) requestJSON(r request, m *mediaJSON) requestJSON {
	out := requestJSON{
		ID: r.id, Status: r.status, Type: r.title.key.kind, CreatedAt: r.createdAt, UpdatedAt: r.createdAt,
		RequestedBy: userJSON(r.by, c.requestedBy(r.by.id)), ModifiedBy: userJSON(r.by, 0), Media: m,
		Seasons: r.seasons, SeasonCount: len(r.seasons),
		ServerID: serverID, ProfileID: profileID, ProfileName: serverName,
		Tags: []int{}, CanRemove: c.viewer.IsAdmin() || r.status == requestPending,
	}
	if c.viewer.IsAdmin() {
		out.RootFolder = r.title.rootFolder
	}
	return out
}

// downloadStatus is Seerr's DownloadingItem.
type downloadStatus struct {
	MediaType               string  `json:"mediaType"`
	ExternalID              int64   `json:"externalId"`
	Size                    int64   `json:"size"`
	SizeLeft                int64   `json:"sizeLeft"`
	Status                  string  `json:"status"`
	TimeLeft                string  `json:"timeLeft"`
	EstimatedCompletionTime *string `json:"estimatedCompletionTime"`
	Title                   string  `json:"title"`
	DownloadID              string  `json:"downloadId"`
}

func downloadStatusOf(d acquire.ActiveDownload, kind string, libraryID int64) downloadStatus {
	out := downloadStatus{
		MediaType: kind, ExternalID: libraryID, Size: d.Size, SizeLeft: d.Size,
		Status: d.Status, TimeLeft: "00:00:00", Title: d.ReleaseTitle, DownloadID: d.InfoHash,
	}
	if d.Paused {
		out.Status = "paused"
	}
	if d.Status == media.DownloadCompleted {
		out.SizeLeft = 0
	}
	if p := d.Progress; p != nil && p.BytesTotal > 0 {
		out.Size, out.SizeLeft = p.BytesTotal, p.BytesTotal-p.BytesCompleted
		if p.ETA > 0 {
			eta := time.Now().Add(p.ETA).UTC().Format(time.RFC3339)
			out.EstimatedCompletionTime = &eta
			out.TimeLeft = clock(p.ETA)
		}
	}
	return out
}

// clock formats d as Radarr does: HH:MM:SS.
func clock(d time.Duration) string {
	s := int64(d.Seconds())
	return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
}

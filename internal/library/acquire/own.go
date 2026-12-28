package acquire

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"generic-arr-project/internal/importer"
	"generic-arr-project/internal/indexer"
	"generic-arr-project/internal/library/apperr"
	"generic-arr-project/internal/release"
	"generic-arr-project/internal/torrent"
)

// unnamedRelease is the title of a magnet link without a name, until its
// metadata arrives.
const unnamedRelease = "Name not known yet"

// OwnRelease is a release the user supplies: a magnet link or the contents
// of a .torrent file.
type OwnRelease struct {
	Magnet  string
	Torrent []byte
}

// identify checks the release and reads what it says about itself.
func (o OwnRelease) identify() (torrent.Identity, indexer.TorrentSource, error) {
	magnet := strings.TrimSpace(o.Magnet)
	switch {
	case magnet == "" && len(o.Torrent) == 0:
		return torrent.Identity{}, indexer.TorrentSource{}, apperr.Invalid("magnet", "Paste a magnet link or choose a .torrent file.")
	case magnet != "" && len(o.Torrent) > 0:
		return torrent.Identity{}, indexer.TorrentSource{}, apperr.Invalid("magnet", "Add a magnet link or a .torrent file, not both.")
	case magnet != "":
		id, err := torrent.IdentifyMagnet(magnet)
		if err != nil {
			return id, indexer.TorrentSource{}, apperr.Invalid("magnet", "That isn’t a complete magnet link. It should start with magnet:?xt=urn:btih:")
		}
		return id, indexer.TorrentSource{Magnet: magnet}, nil
	default:
		id, err := torrent.IdentifyTorrent(o.Torrent)
		if err != nil {
			return id, indexer.TorrentSource{}, apperr.Invalid("torrent", "That file isn’t a .torrent file arrd can read.")
		}
		return id, indexer.TorrentSource{MetaInfo: o.Torrent}, nil
	}
}

// GrabOwn downloads the user's own release for t, whatever its name says.
// Like Grab, it first adds t's movie or series to the library if needed.
func (s *Service) GrabOwn(ctx context.Context, t Target, own OwnRelease) (Download, error) {
	id, src, err := own.identify()
	if err != nil {
		return Download{}, err
	}
	// Checked first so that an unusable VPN leaves the library as it was.
	if err := s.engine.WithEngine(func(*torrent.Engine) error { return nil }); err != nil {
		return Download{}, err
	}
	if err := s.ensureInLibrary(ctx, t); err != nil {
		return Download{}, err
	}
	w, err := s.resolve(ctx, t)
	if err != nil {
		return Download{}, err
	}
	target, err := w.claim(ctx, t.wholeRelease(), byUser)
	if err != nil {
		return Download{}, err
	}
	title := id.Name
	if title == "" {
		title = unnamedRelease
	}
	return s.add(ctx, target, addition{title: title, size: id.Size, source: src, from: "the user"})
}

// wholeRelease describes a release holding exactly what t names, for
// claiming when the release's own name is not to be trusted.
func (t Target) wholeRelease() release.Info {
	switch t.Kind {
	case KindCollection:
		return release.Info{MoviePack: true}
	case KindSeries:
		return release.Info{IsTV: true, SeasonPack: true, MultiSeason: true, CompleteSeries: true}
	case KindSeason:
		return release.Info{IsTV: true, Season: *t.Season, SeasonPack: true}
	case KindEpisode:
		return release.Info{IsTV: true, Season: *t.Season, Episodes: []int{*t.Episode}}
	default:
		return release.Info{}
	}
}

// releaseQuality is the quality a release's name states or, when it states
// none, its largest video file's name.
func releaseQuality(name string, files []torrent.File) string {
	info := release.Parse(name)
	if info.Source != release.SourceUnknown || info.Resolution != 0 {
		return info.Quality()
	}
	var largest importer.File
	for _, f := range importer.VideoFiles(importerFiles(files)) {
		if f.Size > largest.Size {
			largest = f
		}
	}
	return release.Parse(filepath.Base(largest.Path)).Quality()
}

func importerFiles(files []torrent.File) []importer.File {
	out := make([]importer.File, len(files))
	for i, f := range files {
		out[i] = importer.File{Path: f.Path, Size: f.Size}
	}
	return out
}

// errAlreadyInLibrary means a download brought nothing that was missing.
var errAlreadyInLibrary = errors.New("everything in this download is already in your library")

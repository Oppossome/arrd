package torrent

import (
	"bytes"
	"errors"
	"fmt"

	atorrent "github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
)

// Identity is what a magnet link or .torrent file says about its torrent.
type Identity struct {
	InfoHash string // hex
	Name     string // empty if a magnet link does not name its torrent
	Size     int64  // 0 for a magnet link
}

var errNoInfoHash = errors.New("no BitTorrent v1 info hash")

// IdentifyMagnet parses a magnet link without adding it.
func IdentifyMagnet(uri string) (Identity, error) {
	spec, err := atorrent.TorrentSpecFromMagnetUri(uri)
	if err != nil {
		return Identity{}, fmt.Errorf("parse magnet: %w", err)
	}
	if spec.InfoHash.IsZero() {
		return Identity{}, fmt.Errorf("parse magnet: %w", errNoInfoHash)
	}
	return Identity{InfoHash: spec.InfoHash.HexString(), Name: spec.DisplayName}, nil
}

// IdentifyTorrent parses a bencoded .torrent file without adding it.
func IdentifyTorrent(b []byte) (Identity, error) {
	mi, err := metainfo.Load(bytes.NewReader(b))
	if err != nil {
		return Identity{}, fmt.Errorf("parse .torrent: %w", err)
	}
	info, err := mi.UnmarshalInfo()
	if err != nil {
		return Identity{}, fmt.Errorf("parse .torrent: %w", err)
	}
	if !info.HasV1() {
		return Identity{}, fmt.Errorf("parse .torrent: %w", errNoInfoHash)
	}
	if info.BestName() == "" || info.TotalLength() <= 0 {
		return Identity{}, errors.New("parse .torrent: it lists no files")
	}
	return Identity{InfoHash: mi.HashInfoBytes().HexString(), Name: info.BestName(), Size: info.TotalLength()}, nil
}

package torrent

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	atorrent "github.com/anacrolix/torrent"

	"generic-arr-project/internal/vpn/vpntest"
)

// Neither peers nor trackers are told that they are talking to arrd or
// which library it uses.
func TestEngineIsAnonymous(t *testing.T) {
	tunA, tunB := vpntest.Pair(t)
	mi, _ := makeTorrent(t, t.TempDir(), 1<<20)

	type announce struct{ userAgent, peerID string }
	announces := make(chan announce, 1)
	l, err := tunB.Listen("tcp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case announces <- announce{r.UserAgent(), r.URL.Query().Get("peer_id")}:
		default:
		}
		_, _ = w.Write([]byte("d8:intervali1800e5:peers0:e"))
	})}
	go func() { _ = srv.Serve(l) }()
	defer srv.Close() //nolint:errcheck // test server
	trackerPort := netip.MustParseAddrPort(l.Addr().String()).Port()

	other, err := New(Config{StateDir: t.TempDir(), Network: tunB}, quietLog())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	seen, err := other.AddMetaInfo(mi, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	engine, err := New(Config{StateDir: t.TempDir(), Network: tunA}, quietLog())
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	announced := *mi
	announced.Announce = "http://" + netip.AddrPortFrom(vpntest.AddrB, trackerPort).String() + "/announce"
	dl, err := engine.AddMetaInfo(&announced, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	addr := netip.AddrPortFrom(vpntest.AddrB, uint16(other.ListenPort()))
	dl.t.AddPeers([]atorrent.PeerInfo{{Addr: atorrent.StringAddr(addr.String())}})

	select {
	case a := <-announces:
		if !strings.HasPrefix(a.userAgent, "curl/") || !strings.HasPrefix(a.peerID, "-LT") {
			t.Errorf("tracker saw user agent %q, peer id %q", a.userAgent, a.peerID)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("no announce")
	}

	name, id := peerIdentity(t, seen)
	if name != "" || !strings.HasPrefix(id, "-LT") {
		t.Errorf("peer saw client name %q, peer id %q", name, id)
	}
}

// peerIdentity waits for a peer's extended handshake and returns the client
// name in it and the peer's id.
func peerIdentity(t *testing.T, d *Download) (name, id string) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		for _, c := range d.t.PeerConns() {
			if v, ok := c.PeerClientName.Load().(string); ok {
				return v, string(c.PeerID[:])
			}
		}
	}
	t.Fatal("no peer finished its handshake")
	return "", ""
}

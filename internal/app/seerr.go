package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/rs/zerolog"
)

// seerrPrefix is where the main listener serves the Seerr API. Its own paths
// are the same as arrd's (/api/v1/...).
const seerrPrefix = "/seerr"

const readHeaderTimeout = 10 * time.Second

// withSeerr serves seerr under seerrPrefix and next everywhere else.
func withSeerr(next, seerr http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(seerrPrefix+"/api/", http.StripPrefix(seerrPrefix, seerr))
	mux.Handle("/", next)
	return mux
}

// seerrServer serves the Seerr API on an address of its own, for clients
// that only take a host and port.
type seerrServer struct {
	srv    *http.Server
	addr   net.Addr
	failed chan error // buffered 1
}

// startSeerr listens on addr.
func startSeerr(addr string, seerr http.Handler, log *zerolog.Logger) (*seerrServer, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen for seerr clients on %s: %w", addr, err)
	}
	s := &seerrServer{
		srv:    &http.Server{Handler: seerr, ReadHeaderTimeout: readHeaderTimeout},
		addr:   ln.Addr(),
		failed: make(chan error, 1),
	}
	log.Info().Str("addr", s.addr.String()).Msg("seerr api listening")
	go func() {
		if err := s.srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			s.failed <- err
		}
	}()
	return s, nil
}

// Failed reports that the server stopped on its own; nil, which never
// reports, if there is no server.
func (s *seerrServer) Failed() <-chan error {
	if s == nil {
		return nil
	}
	return s.failed
}

// Shutdown waits for open requests to finish. A nil server has none.
func (s *seerrServer) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	return s.srv.Shutdown(ctx)
}

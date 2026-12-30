package vpn

import "net"

// tunnelListener guarantees that accepted connections have a remote address.
// The netstack returns a nil address once a peer has reset the connection,
// which crashes callers that use it.
type tunnelListener struct{ net.Listener }

// Accept returns the next live connection, dropping any that were reset
// while they waited in the accept queue.
func (l tunnelListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		remote := c.RemoteAddr()
		if remote == nil {
			_ = c.Close() // already reset by the peer
			continue
		}
		return acceptedConn{Conn: c, remote: remote}, nil
	}
}

// acceptedConn remembers the peer's address, so it outlives the connection.
type acceptedConn struct {
	net.Conn
	remote net.Addr
}

func (c acceptedConn) RemoteAddr() net.Addr { return c.remote }

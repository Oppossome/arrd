package vpn

import (
	"errors"
	"net"
	"testing"
)

// queueListener hands out conns in order, then fails with net.ErrClosed.
type queueListener struct {
	net.Listener
	conns []net.Conn
}

func (l *queueListener) Accept() (net.Conn, error) {
	if len(l.conns) == 0 {
		return nil, net.ErrClosed
	}
	c := l.conns[0]
	l.conns = l.conns[1:]
	return c, nil
}

type fakeConn struct {
	net.Conn
	remote net.Addr
	closed bool
}

func (c *fakeConn) RemoteAddr() net.Addr { return c.remote }
func (c *fakeConn) Close() error         { c.closed = true; return nil }

// The netstack reports a nil remote address for a connection that was reset
// before it was accepted. Such a connection must not reach the caller.
func TestListenerDropsConnectionsResetBeforeAccept(t *testing.T) {
	reset := &fakeConn{}
	live := &fakeConn{remote: &net.TCPAddr{IP: net.IPv4(10, 99, 0, 1), Port: 1234}}
	l := tunnelListener{&queueListener{conns: []net.Conn{reset, live}}}

	c, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	if c.RemoteAddr() != live.remote {
		t.Errorf("accepted connection from %v, want %v", c.RemoteAddr(), live.remote)
	}
	if !reset.closed {
		t.Error("the reset connection was not closed")
	}
	if live.closed {
		t.Error("the live connection was closed")
	}
	if _, err := l.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Errorf("accept error = %v, want net.ErrClosed", err)
	}
}

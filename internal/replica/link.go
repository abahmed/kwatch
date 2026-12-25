package replica

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"k8s.io/klog/v2"
)

const (
	// handshakeTimeout bounds opening one connection.
	handshakeTimeout = 10 * time.Second
	// maxSessions bounds the connections a primary serves at once, so
	// what can reach the port cannot use up its memory. Every open
	// dashboard page on a standby holds one.
	maxSessions = 128
	// retryFirst and retryMost bound the wait before a standby connects
	// again.
	retryFirst = 500 * time.Millisecond
	retryMost  = 10 * time.Second
)

// keepAlive finds a peer that is gone without a word (a dead node) in
// about 15 seconds, while the stream has nothing to send.
var keepAlive = net.KeepAliveConfig{Enable: true, Idle: 5 * time.Second,
	Interval: 5 * time.Second, Count: 2}

// writeTimeout ends a connection whose peer takes nothing.
const writeTimeout = 30 * time.Second

// boundedConn fails a write the peer does not take in time.
type boundedConn struct {
	*tls.Conn
	now func() time.Time
}

func (c boundedConn) Write(p []byte) (int, error) {
	err := c.SetWriteDeadline(c.now().Add(writeTimeout))
	if err != nil {
		return 0, err
	}
	return c.Conn.Write(p)
}

// What a connection carries, agreed in the handshake.
const (
	protocolCopy = "kwatch-copy" // the change stream of the state
	protocolWeb  = "kwatch-web"  // requests a standby passes on
)

// Session runs one connection until it ends or ctx does.
type Session func(ctx context.Context, conn net.Conn) error

// Serve accepts standbys on listener until ctx ends: copy sends one the
// state, web answers the requests it passes on. It closes the listener
// and waits for its sessions.
func Serve(
	ctx context.Context, listener net.Listener, id *Identity,
	copy, web Session,
) error {
	config := id.config(protocolCopy, protocolWeb)
	serve := func(ctx context.Context, conn net.Conn) error {
		if protocolOf(conn) == protocolWeb {
			return web(ctx, conn)
		}
		return copy(ctx, conn)
	}
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()
	defer func() { _ = listener.Close() }()
	var sessions sync.WaitGroup
	defer sessions.Wait()
	slots := make(chan struct{}, maxSessions)
	for {
		raw, err := listener.Accept()
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, net.ErrClosed):
			return fmt.Errorf("replica: listener closed: %w", err)
		case err != nil:
			if !pause(ctx, retryFirst) { // out of file descriptors
				return nil
			}
			continue
		}
		select {
		case slots <- struct{}{}:
		default:
			_ = raw.Close()
			continue
		}
		sessions.Go(func() {
			defer func() { <-slots }()
			err := id.run(ctx, tls.Server(raw, config), raw, serve)
			if err != nil && ctx.Err() == nil {
				klog.V(2).InfoS("standby session ended",
					"component", "replica", "reason", err.Error())
			}
		})
	}
}

func protocolOf(conn net.Conn) string {
	bounded, ok := conn.(boundedConn)
	if !ok {
		return ""
	}
	return bounded.ConnectionState().NegotiatedProtocol
}

// run finishes the handshake and hands the connection to session.
func (i *Identity) run(
	ctx context.Context, conn *tls.Conn, raw net.Conn, session Session,
) error {
	defer func() { _ = conn.Close() }()
	if err := i.shake(ctx, conn, raw); err != nil {
		return err
	}
	return session(ctx, boundedConn{conn, i.clock.Now})
}

func (i *Identity) shake(
	ctx context.Context, conn *tls.Conn, raw net.Conn,
) error {
	if tcp, ok := raw.(*net.TCPConn); ok {
		if err := tcp.SetKeepAliveConfig(keepAlive); err != nil {
			return fmt.Errorf("replica: keep-alive: %w", err)
		}
	}
	shake, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	if err := conn.HandshakeContext(shake); err != nil {
		return fmt.Errorf("replica: handshake: %w", err)
	}
	return nil
}

// Follow keeps this standby connected to the primary until ctx ends.
// primary is its address, or "" while none is known.
func Follow(
	ctx context.Context, id *Identity, primary func() string,
	follow Session,
) {
	wait := retryFirst
	last := ""
	for ctx.Err() == nil {
		began := id.clock.Now()
		err := connect(ctx, id, primary(), follow)
		if ctx.Err() != nil {
			return
		}
		if err != nil && err.Error() != last {
			// Said once per reason: a primary that is away repeats it.
			last = err.Error()
			klog.InfoS("standby is not connected to the primary",
				"component", "replica", "reason", last)
		}
		if id.clock.Now().Sub(began) > retryMost {
			wait, last = retryFirst, ""
		}
		if !pause(ctx, wait) {
			return
		}
		wait = min(2*wait, retryMost)
	}
}

var errNoPrimary = errors.New("no primary is known yet")

func connect(
	ctx context.Context, id *Identity, address string, follow Session,
) error {
	conn, err := id.dial(ctx, address, protocolCopy)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	return follow(ctx, conn)
}

// dial opens a proven connection to the primary at address.
func (i *Identity) dial(
	ctx context.Context, address, protocol string,
) (net.Conn, error) {
	if address == "" {
		return nil, errNoPrimary
	}
	dialer := net.Dialer{Timeout: handshakeTimeout}
	raw, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("replica: connect: %w", err)
	}
	conn := tls.Client(raw, i.config(protocol))
	if err := i.shake(ctx, conn, raw); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return boundedConn{conn, i.clock.Now}, nil
}

// pause waits for d and reports false when ctx ended first.
func pause(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

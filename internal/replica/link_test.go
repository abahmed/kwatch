package replica

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testClock is the real clock, moved by ahead.
type testClock struct{ ahead time.Duration }

func (c testClock) Now() time.Time { return time.Now().Add(c.ahead) }

func identityOf(t *testing.T, ca []byte) *Identity {
	t.Helper()
	id, err := NewIdentity(ca, testClock{})
	require.NoError(t, err)
	return id
}

func newCA(t *testing.T) []byte {
	t.Helper()
	ca, err := NewCA(time.Now())
	require.NoError(t, err)
	return ca
}

// primaryOf serves sessions that greet and then wait for the peer. It
// returns the address and how many sessions began.
func primaryOf(t *testing.T, id *Identity) (string, *atomic.Int32) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	began := &atomic.Int32{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, listener, id,
			func(ctx context.Context, conn net.Conn) error {
				began.Add(1)
				_, _ = conn.Write([]byte("hi"))
				stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
				defer stop()
				_, err := io.Copy(io.Discard, conn)
				return err
			}, nil)
	}()
	t.Cleanup(func() {
		cancel()
		assert.NoError(t, <-done)
	})
	return listener.Addr().String(), began
}

func TestStandbyConnectsAgainWhenASessionEnds(t *testing.T) {
	ca := newCA(t)
	address, _ := primaryOf(t, identityOf(t, ca))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	greeted := 0
	asked := 0

	Follow(ctx, identityOf(t, ca), func() string {
		if asked++; asked == 1 {
			return "" // the Lease names nobody yet
		}
		return address
	}, func(_ context.Context, conn net.Conn) error {
		word := make([]byte, 2)
		_, err := io.ReadFull(conn, word)
		require.NoError(t, err)
		if greeted++; greeted == 2 {
			cancel()
		}
		return nil
	})

	assert.Equal(t, 2, greeted)
}

func TestStrangersAreRefused(t *testing.T) {
	address, began := primaryOf(t, identityOf(t, newCA(t)))
	other := identityOf(t, newCA(t))
	bare := &tls.Config{InsecureSkipVerify: true} // #nosec G402 -- a test peer
	noCert := other.config(protocolCopy)
	noCert.Certificates, noCert.InsecureSkipVerify = nil, true

	for name, config := range map[string]*tls.Config{
		"another CA": other.config(protocolCopy), "no certificate": noCert,
		"plain client": bare,
	} {
		conn, err := tls.Dial("tcp", address, config)
		if err == nil {
			_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
			_, err = conn.Read(make([]byte, 1))
			_ = conn.Close()
		}
		assert.Error(t, err, name)
	}
	assert.Zero(t, began.Load())
}

func TestStandbyRefusesAPrimaryOfAnotherCA(t *testing.T) {
	address, began := primaryOf(t, identityOf(t, newCA(t)))

	err := connect(context.Background(), identityOf(t, newCA(t)), address,
		func(context.Context, net.Conn) error { return nil })

	assert.Error(t, err)
	assert.Zero(t, began.Load())
}

func TestIdentityNeedsAUsableCA(t *testing.T) {
	ca := newCA(t)
	_, err := NewIdentity([]byte("nonsense"), testClock{})
	assert.ErrorIs(t, err, ErrCA)
	_, err = NewIdentity(ca, testClock{caLifetime + time.Hour})
	assert.ErrorIs(t, err, ErrCA)
}

package storage

import (
	"bytes"
	"context"
	"io"
	"math/rand/v2"
	"net"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"
)

// tapConn shows each frame written to it to tap, which may change or
// drop the connection. Every frame is written in one Write.
type tapConn struct {
	net.Conn
	tap func(m message, frame []byte) []byte
}

func (c tapConn) Write(p []byte) (int, error) {
	m, err := readMessage(bytes.NewReader(p))
	if err != nil {
		return 0, err
	}
	out := c.tap(m, bytes.Clone(p))
	if out == nil {
		_ = c.Conn.Close()
		return 0, io.ErrClosedPipe
	}
	if _, err := c.Conn.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

// link is one running session between a source and a follower.
type link struct {
	cancel           context.CancelFunc
	acks             chan message
	served, followed chan error
	sent             map[kind]int // frames by kind, read after stop
}

type tapFunc func(m message, frame []byte) []byte

// connect starts a session. tap, when set, sees the primary's frames.
func connect(src *Source, f *Follower, tap tapFunc) *link {
	ctx, cancel := context.WithCancel(context.Background())
	primary, standby := net.Pipe()
	l := &link{cancel: cancel, acks: make(chan message, 1<<16),
		served: make(chan error, 1), followed: make(chan error, 1),
		sent: map[kind]int{}}
	out := tapConn{primary, func(m message, frame []byte) []byte {
		l.sent[m.Kind]++
		if tap != nil {
			return tap(m, frame)
		}
		return frame
	}}
	in := tapConn{standby, func(m message, frame []byte) []byte {
		if m.Kind == kindAck {
			l.acks <- m
		}
		return frame
	}}
	go func() { l.served <- src.Serve(ctx, out) }()
	go func() { l.followed <- f.Follow(ctx, in) }()
	return l
}

// waitSynced blocks until the follower confirms change number n.
func (l *link) waitSynced(t *testing.T, n uint64) {
	t.Helper()
	timeout := time.After(30 * time.Second)
	for {
		select {
		case m := <-l.acks:
			if m.Synced && m.Number >= n {
				return
			}
		case err := <-l.followed:
			t.Fatalf("follower ended: %v", err)
		case <-timeout:
			t.Fatalf("no ack of change %d", n)
		}
	}
}

// stop cuts the session and waits for both sides.
func (l *link) stop() {
	l.cancel()
	<-l.served
	<-l.followed
}

// ends waits for the session to fail by itself.
func (l *link) ends() (served, followed error) {
	followed = <-l.followed
	served = <-l.served
	l.cancel()
	return served, followed
}

func openPrimary(t *testing.T) *Store {
	t.Helper()
	s := openClaimed(t, newFakeClock())
	s.bolt().NoSync = true
	return s
}

func newSource(t *testing.T, s *Store, limits StreamOptions) *Source {
	t.Helper()
	src, err := s.NewSource(limits)
	require.NoError(t, err)
	t.Cleanup(src.Close)
	return src
}

func newFollower(t *testing.T) *Follower {
	t.Helper()
	return followerAt(t, filepath.Join(t.TempDir(), "standby.db"))
}

func followerAt(t *testing.T, path string) *Follower {
	t.Helper()
	f, err := OpenFollower(path, newFakeClock().Now)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	return f
}

type content struct {
	entries   map[string]string
	sequences map[string]uint64
}

func contentOf(t *testing.T, db *bolt.DB) content {
	t.Helper()
	c := content{map[string]string{}, map[string]uint64{}}
	require.NoError(t, db.View(func(tx *bolt.Tx) error {
		for _, name := range streamedBuckets {
			b := tx.Bucket([]byte(name))
			c.sequences[name] = b.Sequence()
			err := b.ForEach(func(k, v []byte) error {
				if replicated(name, k) {
					c.entries[name+"/"+string(k)] = string(v)
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		return nil
	}))
	return c
}

func requireSame(t *testing.T, s *Store, f *Follower) {
	t.Helper()
	require.Equal(t, contentOf(t, s.bolt()), contentOf(t, f.db))
}

// randomWrite makes one write through any of the store's write paths.
func randomWrite(t *testing.T, s *Store, r *rand.Rand) {
	t.Helper()
	key := "k" + strconv.Itoa(r.IntN(1500))
	value := strconv.Itoa(r.IntN(1 << 30))
	var err error
	switch r.IntN(6) {
	case 0, 1:
		err = state(s).Put(key, value)
	case 2:
		err = state(s).Delete(key)
	case 3:
		err = TimelineLog[string](s).Append(key, s.Now(), value)
	case 4:
		items := map[string]Item[string]{}
		for range r.IntN(5) {
			items["f"+strconv.Itoa(r.IntN(9))] = Item[string]{Value: value}
		}
		_, err = NewMirror(FingerprintValues[string](s)).Replace(items)
	case 5:
		err = OutboxValues[string](s).PutAll(map[string]Item[string]{
			key: {Value: value}, value: {Value: key}})
	}
	require.NoError(t, err)
}

func randomWrites(t *testing.T, s *Store, r *rand.Rand, n int) {
	t.Helper()
	for range n {
		randomWrite(t, s, r)
	}
}

// seed fills the state bucket with more than one chunk of entries.
func seed(t *testing.T, s *Store, n int) {
	t.Helper()
	items := map[string]Item[string]{}
	for i := range n {
		items["seed"+strconv.Itoa(10000+i)] = Item[string]{Value: "v"}
	}
	require.NoError(t, state(s).PutAll(items))
}

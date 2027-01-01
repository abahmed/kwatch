package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
)

// Errors that end a session.
var (
	// ErrBacklog means the standby fell behind the backlog; it connects
	// again and does a first sync.
	ErrBacklog = errors.New("store: standby is behind the backlog")
	// ErrRefused means the two sides cannot sync.
	ErrRefused = errors.New("store: standby refused")
)

// FollowerState is what the primary knows of one connected standby.
type FollowerState struct {
	// Confirmed is the newest change on the standby's disk.
	Confirmed uint64
	// Synced is true once its first sync or resume is complete.
	Synced bool
}

// session is the primary's side of one standby connection.
type session struct {
	src  *Source
	conn io.ReadWriteCloser
	sent uint64
	// resume is true when the standby keeps its file.
	resume bool

	mu    sync.Mutex
	state FollowerState
	// late is the change this standby did not confirm in time; nobody
	// waits for it again until it has (stream_confirm.go).
	late uint64
	// live is set by the first acknowledgement: a standby sends none
	// before its first sync or resume is on its disk.
	live bool
}

// Followers lists the connected standbys.
func (src *Source) Followers() []FollowerState {
	src.mu.Lock()
	defer src.mu.Unlock()
	out := make([]FollowerState, 0, len(src.followers))
	for s := range src.followers {
		s.mu.Lock()
		out = append(out, s.state)
		s.mu.Unlock()
	}
	return out
}

// Serve runs one standby's session over conn until ctx ends, the
// connection fails or the source closes. It closes conn. A slow standby
// never holds up a write: it reads from the backlog.
func (src *Source) Serve(
	ctx context.Context, conn io.ReadWriteCloser,
) error {
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	s := &session{src: src, conn: conn}
	lost := make(chan struct{})
	var readers sync.WaitGroup
	err := s.greet()
	if err == nil {
		readers.Add(1)
		go func() {
			defer readers.Done()
			defer close(lost)
			s.readAcks()
		}()
		err = s.run(ctx, lost)
	}
	src.drop(s)
	_ = conn.Close()
	readers.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (src *Source) drop(s *session) {
	src.mu.Lock()
	defer src.mu.Unlock()
	delete(src.followers, s)
	src.wakeWaiters()
}

// greet reads the standby's hello and answers it: resume, first sync
// or refusal.
func (s *session) greet() error {
	hello, err := readMessage(s.conn)
	if err != nil {
		return err
	}
	if reason := s.refusal(hello); reason != "" {
		_ = s.send(message{Kind: kindRefuse, Reason: reason})
		return fmt.Errorf("%w: %s", ErrRefused, reason)
	}
	held := s.src.since(hello.Number)
	s.resume = hello.Synced && hello.Term == s.src.term && held.held
	// A first sync starts at the newest change: everything up to it is
	// in the reads that follow.
	s.sent = held.head
	if s.resume {
		s.sent = hello.Number
	}
	s.src.mu.Lock()
	s.src.followers[s] = struct{}{}
	s.src.mu.Unlock()
	return s.send(message{Kind: kindWelcome, Resume: s.resume,
		Head: held.head, Number: s.sent})
}

func (s *session) refusal(hello message) string {
	switch {
	case hello.Kind != kindHello:
		return "no hello"
	case hello.Format != StreamFormat:
		return "stream format differs"
	case hello.Schema < SchemaVersion:
		// A newer standby migrates this schema when it claims the
		// copy (stream_schema.go); an older one could not read it.
		return "the standby's schema version is older"
	case hello.Term > s.src.term:
		return "the standby has seen a newer term"
	}
	return ""
}

// send stamps the fields every message of a primary carries.
func (s *session) send(m message) error {
	m.Format, m.Schema, m.Term = StreamFormat, SchemaVersion, s.src.term
	return writeMessage(s.conn, m)
}

func (s *session) readAcks() {
	// Closing unblocks a send to a standby that went away.
	defer func() { _ = s.conn.Close() }()
	for {
		m, err := readMessage(s.conn)
		if err != nil || m.Kind != kindAck {
			return
		}
		s.mu.Lock()
		s.state = FollowerState{Confirmed: m.Number, Synced: m.Synced}
		s.live = true
		s.mu.Unlock()
		s.src.mu.Lock()
		s.src.wakeWaiters()
		s.src.mu.Unlock()
	}
}

// run does the first sync when needed and then sends changes.
func (s *session) run(ctx context.Context, lost <-chan struct{}) error {
	if !s.resume {
		if err := s.firstSync(); err != nil {
			return err
		}
	}
	for {
		wait, err := s.flush()
		if err != nil {
			return err
		}
		select {
		case <-wait:
		case <-lost:
			return io.ErrUnexpectedEOF
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// flush sends every change after the last one sent and returns the
// channel that closes at the next one.
func (s *session) flush() (<-chan struct{}, error) {
	p := s.src.since(s.sent)
	switch {
	case p.closed:
		return nil, ErrSourceClosed
	case !p.held:
		return nil, ErrBacklog
	}
	return p.changed, s.sendChanges(p, p.head)
}

// sendChanges sends the pending changes up to number last.
func (s *session) sendChanges(p pending, last uint64) error {
	for _, c := range p.changes {
		if c.number > last {
			break
		}
		err := s.send(message{Kind: kindChange, Number: c.number,
			Head: p.head, Ops: c.ops})
		if err != nil {
			return err
		}
		s.sent = c.number
	}
	return nil
}

// firstSync sends the whole content in short reads, with the changes
// made meanwhile between them, then the checksum at one number. A chunk
// is read after every change sent before it, and every later change to
// its keys is sent after it, so the standby ends equal to the primary.
func (s *session) firstSync() error {
	for from := (position{}); !from.done(); {
		if _, err := s.flush(); err != nil {
			return err
		}
		part, err := s.src.read(from)
		if err != nil {
			return err
		}
		err = s.send(message{Kind: kindChunk, Bucket: part.bucket,
			Pairs: part.pairs, Sequence: part.sequence})
		if err != nil {
			return err
		}
		from = part.next
	}
	point, err := s.src.checkpoint()
	if err != nil {
		return err
	}
	if err := s.flushTo(point.number); err != nil {
		return err
	}
	return s.send(message{Kind: kindEnd, Number: point.number,
		Sum: point.sum, Sequences: point.sequences})
}

// flushTo sends the changes up to number last and no further.
func (s *session) flushTo(last uint64) error {
	p := s.src.since(s.sent)
	switch {
	case p.closed:
		return ErrSourceClosed
	case !p.held:
		return ErrBacklog
	}
	return s.sendChanges(p, last)
}

package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	bolt "go.etcd.io/bbolt"
	"k8s.io/klog/v2"
)

// following is the standby's side of one connection.
type following struct {
	f      *Follower
	conn   io.ReadWriteCloser
	term   uint64
	number uint64   // newest change applied
	temp   *bolt.DB // the file of a first sync; nil once live
	// schema is the primary's schema version, which the copy keeps.
	schema uint64
}

// Follow runs one session with a primary until ctx ends or the session
// fails, and closes conn. The next call resumes where this one stopped
// when the primary still holds the changes.
func (f *Follower) Follow(
	ctx context.Context, conn io.ReadWriteCloser,
) error {
	f.run.Lock()
	defer f.run.Unlock()
	defer func() { _ = conn.Close() }()
	if f.db == nil {
		return ErrFollowerClosed
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	s := &following{f: f, conn: conn}
	defer s.leave()
	err := s.start()
	for err == nil {
		err = s.step()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (s *following) leave() {
	if s.temp != nil {
		_ = s.temp.Close()
		_ = os.Remove(s.f.path + syncSuffix)
	}
	s.f.note(func(st *FollowerStatus) { st.Connected = false })
}

// start says what this standby holds and reads the answer.
func (s *following) start() error {
	term, welcome, err := s.greet()
	if err != nil {
		return err
	}
	if err := s.accept(welcome, term); err != nil {
		return err
	}
	s.f.note(func(st *FollowerStatus) {
		st.Term, st.Head, st.Connected = welcome.Term, welcome.Head, true
		st.Synced = welcome.Resume && s.number >= welcome.Head
		st.Led = false
		if !welcome.Resume {
			st.Number = 0 // an earlier term's number says nothing
		}
	})
	if welcome.Resume {
		return s.ack()
	}
	return nil
}

// greet sends the hello and returns the term held and the welcome.
func (s *following) greet() (uint64, message, error) {
	term, number, valid, err := s.f.held()
	if err != nil {
		return 0, message{}, err
	}
	err = writeMessage(s.conn, message{Kind: kindHello,
		Format: StreamFormat, Schema: SchemaVersion,
		Term: term, Number: number, Synced: valid})
	if err != nil {
		return 0, message{}, err
	}
	welcome, err := readMessage(s.conn)
	if err != nil {
		return 0, message{}, err
	}
	return term, welcome, checkWelcome(welcome, term)
}

// accept takes the primary's term and schema, held above term, and
// opens the file of a first sync.
func (s *following) accept(welcome message, term uint64) error {
	s.schema = welcome.Schema
	if welcome.Resume {
		if err := s.checkSchema(); err != nil {
			return err
		}
	}
	if welcome.Term > term {
		if err := s.f.seeTerm(welcome.Term); err != nil {
			return err
		}
	}
	s.term, s.number = welcome.Term, welcome.Number
	if welcome.Resume {
		return nil
	}
	return s.newTemp()
}

func checkWelcome(m message, seen uint64) error {
	switch {
	case m.Kind == kindRefuse:
		return fmt.Errorf("%w: %s", ErrRefused, m.Reason)
	case m.Kind != kindWelcome:
		return ErrStream
	case m.Format != StreamFormat || !followable(m.Schema):
		return fmt.Errorf("%w: stream format %d, schema %d",
			ErrRefused, m.Format, m.Schema)
	case m.Term < seen:
		return ErrOldTerm
	}
	return nil
}

// checkSchema refuses to resume a copy whose schema is not the
// primary's: it forgets its position and syncs again next time.
func (s *following) checkSchema() error {
	schema, err := copySchema(s.f.db)
	if err != nil || schema == s.schema {
		return err
	}
	return errors.Join(errSchemaChanged, forgetPosition(s.f.db))
}

func (s *following) newTemp() error {
	path := s.f.path + syncSuffix
	_ = os.Remove(path)
	db, err := openCopyFile(path)
	if err != nil {
		return fmt.Errorf("store: open sync file: %w", err)
	}
	// Synced to disk once, before it replaces the standby's file.
	db.NoSync = true
	s.temp = db
	return nil
}

func (s *following) target() *bolt.DB {
	if s.temp != nil {
		return s.temp
	}
	return s.f.db
}

// step reads and applies one message.
func (s *following) step() error {
	m, err := readMessage(s.conn)
	if err != nil {
		return err
	}
	switch {
	case m.Term < s.term:
		return ErrOldTerm
	case m.Term != s.term:
		return ErrStream
	case m.Kind == kindChange:
		return s.change(m)
	case m.Kind == kindChunk && s.temp != nil:
		return s.chunk(m)
	case m.Kind == kindEnd && s.temp != nil:
		return s.finish(m)
	}
	return ErrStream
}

// change applies one committed transaction of the primary.
func (s *following) change(m message) error {
	if m.Number != s.number+1 {
		return fmt.Errorf("%w: change %d after %d",
			ErrStream, m.Number, s.number)
	}
	live := s.temp == nil
	err := s.target().Update(func(tx *bolt.Tx) error {
		for _, o := range m.Ops {
			if err := applyOp(tx, o); err != nil {
				return err
			}
		}
		if !live {
			return nil
		}
		return putPosition(tx, s.term, m.Number)
	})
	if err != nil {
		return fmt.Errorf("store: apply change: %w", err)
	}
	s.number = m.Number
	if !live {
		s.f.note(func(st *FollowerStatus) { st.Head = m.Head })
		return nil
	}
	s.f.note(func(st *FollowerStatus) {
		st.Number, st.Head = m.Number, max(m.Head, m.Number)
		st.Synced = m.Number >= m.Head
	})
	return s.ack()
}

func applyOp(tx *bolt.Tx, o op) error {
	b, err := tx.CreateBucketIfNotExists([]byte(o.Bucket))
	if err != nil {
		return err
	}
	switch o.Kind {
	case opPut:
		return b.Put(o.Key, o.Value)
	case opDelete:
		return b.Delete(o.Key)
	case opSequence:
		return b.SetSequence(o.Sequence)
	}
	return ErrStream
}

func putPosition(tx *bolt.Tx, term, number uint64) error {
	meta := tx.Bucket(metaBucket)
	if err := meta.Put(replTermKey, writeUint(term)); err != nil {
		return err
	}
	return meta.Put(replNumberKey, writeUint(number))
}

// chunk writes one short read of the primary into the sync file.
func (s *following) chunk(m message) error {
	err := s.temp.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists([]byte(m.Bucket))
		if err != nil {
			return err
		}
		for _, p := range m.Pairs {
			if err := b.Put(p.Key, p.Value); err != nil {
				return err
			}
		}
		return b.SetSequence(m.Sequence)
	})
	if err != nil {
		return fmt.Errorf("store: write sync chunk: %w", err)
	}
	return nil
}

// finish checks the sync file against the primary's checksum and puts
// it in place of the standby's file.
func (s *following) finish(m message) error {
	if m.Number != s.number {
		return fmt.Errorf("%w: checksum of change %d at %d",
			ErrStream, m.Number, s.number)
	}
	sum, sequences, err := fileSum(s.temp)
	if err != nil {
		return err
	}
	if sum != digestSum(m.Sum) || !sameSequences(sequences, m.Sequences) {
		return ErrChecksum
	}
	if err := s.install(); err != nil {
		return err
	}
	s.f.note(func(st *FollowerStatus) {
		st.Number, st.Head = s.number, s.number
		st.Synced = true
	})
	klog.InfoS("this standby has the whole state", "component", "state",
		"operation", "follow", "term", s.f.Status().Term,
		"number", s.number)
	return s.ack()
}

// install makes the sync file the standby's file. Until the rename the
// old file is whole.
func (s *following) install() error {
	err := s.temp.Update(func(tx *bolt.Tx) error {
		meta := tx.Bucket(metaBucket)
		if err := meta.Put(epochKey, writeUint(s.term)); err != nil {
			return err
		}
		if err := putSchema(tx, s.schema); err != nil {
			return err
		}
		return putPosition(tx, s.term, s.number)
	})
	err = errors.Join(err, s.temp.Sync(), s.temp.Close())
	s.temp = nil
	tmp := s.f.path + syncSuffix
	if err == nil {
		err = os.Rename(tmp, s.f.path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("store: install sync file: %w", err)
	}
	if err := syncDir(filepath.Dir(s.f.path)); err != nil {
		return fmt.Errorf("store: install sync file: %w", err)
	}
	old := s.f.db
	s.f.db, err = openCopyFile(s.f.path)
	return errors.Join(err, old.Close())
}

// ack tells the primary what is on disk.
func (s *following) ack() error {
	return writeMessage(s.conn, message{Kind: kindAck, Term: s.term,
		Number: s.number, Synced: s.f.Status().Synced})
}

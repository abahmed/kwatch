package storage

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	bolt "go.etcd.io/bbolt"
	"k8s.io/klog/v2"
)

var (
	// ErrOldTerm means the primary's term is older than one this standby
	// has seen; nothing of it is applied.
	ErrOldTerm = errors.New("store: primary has an older term")
	// ErrStream means the primary sent something that does not follow.
	ErrStream = errors.New("store: stream out of order")
	// ErrChecksum means a first sync did not give the primary's content.
	ErrChecksum = errors.New("store: first sync checksum differs")
	// ErrFollowerClosed means the standby's file is closed.
	ErrFollowerClosed = errors.New("store: standby file closed")
)

// Where a standby's file stands. It is valid only while its term equals
// the file's claim epoch: a claim of the file itself raises the epoch.
var (
	replTermKey   = []byte("repl.term")
	replNumberKey = []byte("repl.number")
)

// syncSuffix names the file a first sync is written to.
const syncSuffix = ".sync"

// FollowerStatus is what a standby knows of itself.
type FollowerStatus struct {
	// Term is the highest term seen; Number the newest change on disk.
	Term, Number uint64
	// Head is the primary's newest change, as last heard.
	Head      uint64
	Connected bool
	// Synced is true while connected, past any first sync and not
	// behind Head.
	Synced bool
	// Complete is Synced as it was when the connection ended.
	Complete bool
	// Led is true for a file its own replica led with in Term, until it
	// follows: it holds everything of that term.
	Led bool
	// CaughtUpAt is the last time Synced was true, by the standby's
	// clock; zero before. It is kept in memory only.
	CaughtUpAt time.Time
}

// Lag is how many changes the standby is behind the primary.
func (s FollowerStatus) Lag() uint64 {
	if s.Head < s.Number {
		return 0
	}
	return s.Head - s.Number
}

// Follower keeps a copy of a primary's state file. It never claims the
// file and never decodes a value. To take over, stop Follow, Close the
// follower, then Open and Claim the file: the claim is one term above
// the highest seen.
type Follower struct {
	path string
	now  func() time.Time

	run sync.Mutex // held by Follow and Close; guards db
	db  *bolt.DB

	mu     sync.Mutex
	status FollowerStatus
}

// errFileReplaced: while this process waited for the file, its holder put
// a rewritten one in its place (Reclaim). The open one is no longer it.
var errFileReplaced = errors.New("store: the state file was replaced " +
	"while it was opened")

// OpenFollower opens or creates the standby's file. A file that cannot
// be used is set aside: it is only a copy.
func OpenFollower(path string, now func() time.Time) (*Follower, error) {
	_ = os.Remove(path + syncSuffix)
	before, _ := os.Stat(path)
	db, err := openCopyFile(path)
	var bad *unusableError
	if errors.As(err, &bad) {
		klog.ErrorS(bad.cause, "standby file set aside",
			"component", "state", "operation", "follow")
		aside := freeCopyName(path, now())
		if err := quarantine(path, aside); err != nil {
			return nil, fmt.Errorf("store: set aside %s: %w", path, err)
		}
		pruneCopies(path, aside)
		db, err = openCopyFile(path)
	}
	if err != nil {
		return nil, fmt.Errorf("store: open standby file: %w", err)
	}
	if after, err := os.Stat(path); before != nil && bad == nil &&
		(err != nil || !os.SameFile(before, after)) {
		_ = db.Close()
		return nil, errFileReplaced
	}
	f := &Follower{path: path, now: now, db: db}
	term, number, valid, err := f.held()
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	f.status = FollowerStatus{Term: term, Number: number,
		Led: term != 0 && !valid}
	return f, nil
}

// Close releases the file. Stop Follow first: Close waits for it.
func (f *Follower) Close() error {
	f.run.Lock()
	defer f.run.Unlock()
	if f.db == nil {
		return nil
	}
	db := f.db
	f.db = nil
	return db.Close()
}

// Status returns where the standby stands.
func (f *Follower) Status() FollowerStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seeSynced()
	return f.status
}

func (f *Follower) note(change func(*FollowerStatus)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(&f.status)
	if f.status.Connected {
		f.status.Complete = f.status.Synced
	}
	f.status.Synced = f.status.Synced && f.status.Connected
	f.seeSynced()
}

// seeSynced moves CaughtUpAt to now while the standby is in sync. The
// caller holds f.mu.
func (f *Follower) seeSynced() {
	if f.status.Synced && f.now != nil {
		f.status.CaughtUpAt = f.now()
	}
}

// held reads the term seen and the position; valid is false when there
// is no position to resume from.
func (f *Follower) held() (term, number uint64, valid bool, err error) {
	err = f.db.View(func(tx *bolt.Tx) error {
		meta := tx.Bucket(metaBucket)
		term = readUint(meta.Get(epochKey))
		valid = term != 0 && readUint(meta.Get(replTermKey)) == term
		if valid {
			number = readUint(meta.Get(replNumberKey))
		}
		return nil
	})
	return term, number, valid, err
}

// seeTerm stores a newer term before anything of it is applied, so an
// older primary is refused from now on, also after a restart.
func (f *Follower) seeTerm(term uint64) error {
	return f.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(metaBucket).Put(epochKey, writeUint(term))
	})
}

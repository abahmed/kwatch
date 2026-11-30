package storage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	bolt "go.etcd.io/bbolt"
	"k8s.io/klog/v2"
)

// SchemaVersion is the on-disk format version. Any change to a persisted
// layout must bump it and add the step from the previous version to
// migrations (migrate.go), which converts an older file in place at
// Open. A file with no complete chain of steps (or a newer one) is moved
// aside and replaced by a fresh store (see reset.go); only the queued
// deliveries and thread ids are copied across (see reset_carry.go).
const SchemaVersion = 2

// Errors returned by the store.
var (
	// ErrFenced means a later writer has claimed the store, or this
	// handle was abandoned by a newer claim in this process.
	ErrFenced = errors.New("store claimed by a newer lease holder")
	// ErrNotClaimed means a write was attempted before Claim.
	ErrNotClaimed = errors.New("store not claimed")
	// ErrAlreadyClaimed means Claim was called twice on one handle. A
	// new leadership term takes a new handle with ClaimNew.
	ErrAlreadyClaimed = errors.New("store handle already claimed")
	// ErrRepairPending means the file is unusable and will be reset by
	// the first Claim; until then nothing can be read.
	ErrRepairPending = errors.New("store reset pending until claim")
	// errMissingContext rejects a nil context rather than silently
	// substituting an unbounded background context for a bounded scan.
	errMissingContext = errors.New("store scan requires a context")
)

var (
	metaBucket = []byte("meta")
	versionKey = []byte("schema.version")
	epochKey   = []byte("lease.epoch")
	// lastCopyKey keeps lastCopy across restarts (reclaim.go); a file
	// without it has had no rewrite measured.
	lastCopyKey = []byte("reclaim.lastCopy")
	// lastCopyLogicalKey keeps the data size that copy held; a file
	// without it (an older release) has an unknown one.
	lastCopyLogicalKey = []byte("reclaim.lastCopyLogical")
	openTimeout        = 5 * time.Second
)

// Options configures Open.
type Options struct {
	// Now is the clock used for record timestamps, expiry and
	// retention. It is required.
	Now func() time.Time
	// SizeCap is the logical size limit the compactor enforces. Open
	// copy-compacts a file that grew a quarter past it (shrink.go). Zero
	// means DefaultSizeCap.
	SizeCap int64
	// FreeSpace reports the free bytes on the volume holding a path. It
	// guards the startup copy; nil uses the operating system.
	FreeSpace func(path string) (uint64, error)
	// VolumeLimit is the real size limit of the volume holding the
	// file, when it is smaller than what the file system reports. An
	// emptyDir with a sizeLimit reports the node's disk, but the kubelet
	// evicts the Pod once the volume passes its sizeLimit; pass that
	// limit here. The free space for the startup copy is then at most
	// VolumeLimit minus the bytes already in the file's directory. Zero
	// trusts FreeSpace alone.
	VolumeLimit int64
	// DeferRepair opens the file in inspect state: nothing is written
	// before the first Claim, which the caller makes only once it holds
	// the Lease. The file is opened read-only (a missing file is not
	// created, and reads find nothing), an unusable file is not
	// deleted, and an oversized one is not rewritten until Claim.
	// Pending reports what Claim will do. False repairs during Open.
	DeferRepair bool
	// SkipPageCheck, with DeferRepair, skips the walk over every page
	// the open does (seconds on a large file). It is for a short peek
	// that reads a few values and closes, before the real open checks
	// the file: a damaged page can then make a read panic instead of
	// failing the open, so the caller must recover. Never Claim such a
	// handle.
	SkipPageCheck bool
	// Cipher opens sealed values. With Encrypt, every write is sealed
	// and the compactor seals the rest of the file (see recrypt.go).
	// Without Encrypt but with a Cipher, sealed values are opened and
	// the compactor writes them back plain.
	Cipher  *Cipher
	Encrypt bool
}

// Store is a handle on an open state file. Handles from Open start
// unclaimed: they can read but not write. Claim binds a handle to one
// claim epoch for its whole life.
type Store struct {
	*file
	epoch     atomic.Uint64
	abandoned atomic.Bool
}

// file is what every handle of one open state file shares.
type file struct {
	path    string
	now     func() time.Time
	sizeCap int64
	free    freeSpaceFunc
	// volumeLimit is Options.VolumeLimit; zero means no volume budget.
	volumeLimit int64
	// cipher opens sealed values; encrypt says new writes are sealed.
	cipher  *Cipher
	encrypt bool

	// gate keeps writes out while the file is rewritten or claimed:
	// writes hold it shared, those two hold it exclusively. Take it
	// before mu, never after.
	gate sync.RWMutex

	mu      sync.RWMutex
	db      *bolt.DB       // nil while a reset is pending or absent
	closed  bool           // Close ran; the file must not be reopened
	absent  bool           // no file yet; Claim creates it
	inspect bool           // db is read-only until Claim
	reset   *Reset         // the reset Open or Claim performed
	pending *unusableError // a reset deferred until Claim
	shrink  bool           // a rewrite deferred until Claim
	// lastCopy is the size the last online rewrite left (reclaim.go);
	// copyNoGain says one gained nothing. Both are held under gate.
	lastCopy        int64
	lastCopyLogical int64
	copyNoGain      bool
	retry           reclaimBackoff // after failed rewrites (reclaim_backoff.go)
	latest          *Store         // the newest claimed handle
	closers         []func()       // run once by Close, before the file closes

	writes   map[Bucket]*atomic.Uint64 // see generation in mirror.go
	counters counters

	done     chan struct{} // closed once Close has returned
	doneOnce sync.Once
}

// Open opens or creates the state file at path. The directory is created
// with owner-only permissions; the file is 0600. A file with another
// schema version, or one bbolt cannot read, is moved aside and a fresh
// store is created; Reset reports it. With
// Options.DeferRepair the deletion and the oversize rewrite wait for
// Claim. Open fails only when the file cannot be opened at all, for
// example while another process holds it.
func Open(path string, options Options) (*Store, error) {
	if options.Now == nil {
		return nil, errors.New("store: clock is required")
	}
	if options.Encrypt && options.Cipher == nil {
		return nil, ErrEncryptedNoKey
	}
	opening := startStep("open")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("store: create directory: %w", err)
	}
	f := &file{
		path: path, now: options.Now,
		sizeCap: capOrDefault(options.SizeCap), free: freeSpaceOf(options),
		volumeLimit: options.VolumeLimit, writes: newGenerations(),
		cipher: options.Cipher, encrypt: options.Encrypt && options.Cipher != nil,
		done: make(chan struct{}),
	}
	var db *bolt.DB
	var err error
	if options.DeferRepair {
		db, f.absent, err = openForInspection(path, !options.SkipPageCheck)
	} else {
		db, err = openCheckedFree(path, f.free)
	}
	var bad *unusableError
	if err != nil && !errors.As(err, &bad) {
		return nil, err
	}
	f.db, f.pending = db, bad
	f.inspect = options.DeferRepair && db != nil
	f.shrink = db != nil && oversized(path, f.sizeCap)
	if !options.DeferRepair {
		if err := f.repair(); err != nil {
			return nil, err
		}
	}
	if !options.SkipPageCheck {
		if err := f.checkOpenKey(); err != nil {
			_ = f.db.Close()
			return nil, err
		}
	}
	logOpened(path, options.DeferRepair, f.absent, opening.end())
	return &Store{file: f}, nil
}

// logOpened says what Open found and how long it took, so a slow start
// can be traced to the file instead of showing as a silent gap.
func logOpened(path string, deferred, absent bool, took time.Duration) {
	size, _ := fileSize(path)
	klog.InfoS("state file opened", "component", "state",
		"operation", "open", "fileBytes", size,
		"schemaVersion", SchemaVersion, "newFile", absent,
		"repairDeferred", deferred, "durationMs", took.Milliseconds())
}

// repair performs the pending reset and rewrite. It runs once, under
// the file lock, before anything is written.
func (f *file) repair() error {
	// A copy a crash left half written only takes room, and with a
	// volume limit it would count as used: drop it before anything
	// measures free space. Only the claimer writes copies.
	removeLeftoverCopy(f.path)
	if err := f.openForWriting(); err != nil {
		return err
	}
	if f.pending != nil {
		db, carried, skipped, err := resetFile(
			f.path, f.pending, f.volumeLimit, f.now())
		if err != nil {
			return err
		}
		// Records the reset could not carry are lost like any value that
		// does not decode, and counted with them.
		f.counters.corrupt.Add(uint64(skipped))
		f.db, f.reset, f.pending = db, &Reset{
			Reason: f.pending.reason, OldVersion: f.pending.version,
			CarriedRecords: carried, SkippedRecords: skipped,
		}, nil
	}
	if f.shrink {
		db, err := compactOversized(f.db, f.path, f.sizeCap, f.free)
		if err != nil {
			f.db = nil
			return err
		}
		f.db, f.shrink = db, false
	}
	return nil
}

// openForWriting replaces the read-only handle of a deferred Open with
// a writable one, creating the file and its buckets when needed.
func (f *file) openForWriting() error {
	if !f.absent && !f.inspect {
		return nil
	}
	if f.db != nil {
		if err := f.db.Close(); err != nil {
			return fmt.Errorf("store: close inspected file: %w", err)
		}
		f.db = nil
	}
	var db *bolt.DB
	var err error
	if f.absent {
		db, err = openChecked(f.path)
	} else {
		db, err = openWritable(f.path, f.free)
	}
	var bad *unusableError
	if err != nil && !errors.As(err, &bad) {
		return err
	}
	f.db, f.absent, f.inspect = db, false, false
	if bad != nil {
		f.pending = bad
	}
	return nil
}

// Close runs the OnClose functions, then releases the file for every
// handle of it.
func (s *Store) Close() error {
	defer s.doneOnce.Do(func() { close(s.done) })
	s.mu.Lock()
	closers := s.closers
	s.closers = nil
	s.mu.Unlock()
	for _, fn := range closers {
		fn()
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

// OnClose registers fn to run once when the file is closed, while it
// can still be written. A view that holds back writes, such as the
// pipeline's fingerprints, uses it for its final write. fn must be
// short: Close waits for it.
func (s *Store) OnClose(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closers = append(s.closers, fn)
}

// Reset reports whether Open or Claim replaced an unusable file, and how.
func (s *Store) Reset() (Reset, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.reset == nil {
		return Reset{}, false
	}
	return *s.reset, true
}

// Pending reports the reset that the first Claim will perform on a file
// opened with Options.DeferRepair.
func (s *Store) Pending() (Reset, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.pending == nil {
		return Reset{}, false
	}
	return Reset{
		Reason: s.pending.reason, OldVersion: s.pending.version,
	}, true
}

// Now returns the store clock's current time.
func (s *Store) Now() time.Time {
	return s.now()
}

// Claim binds this unclaimed handle to a new epoch and returns it. It
// first performs any repair that Open deferred. The epoch is a
// store-local counter: every claim stores the previous value plus one,
// so a claim always succeeds and supersedes earlier holders, in this
// process (whose handles are abandoned at once) and in any other (whose
// next write sees the newer stored epoch). The caller must hold the
// leader Lease; the counter never depends on Lease fields, so a deleted
// or renamed Lease cannot make the file unclaimable.
func (s *Store) Claim() (uint64, error) {
	if s.epoch.Load() != 0 {
		return 0, ErrAlreadyClaimed
	}
	return s.claimInto(s)
}

// ClaimNew returns a new handle on the same file bound to a new epoch,
// for a leadership term that reuses an open file. Every earlier handle
// is abandoned: goroutines still holding one get ErrFenced.
func (s *Store) ClaimNew() (*Store, error) {
	next := &Store{file: s.file}
	if _, err := s.claimInto(next); err != nil {
		return nil, err
	}
	return next, nil
}

func (f *file) claimInto(handle *Store) (uint64, error) {
	f.gate.Lock()
	defer f.gate.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	repairing := startStep("repair")
	err := f.repair()
	repairing.end()
	if err != nil {
		return 0, err
	}
	var epoch uint64
	var lastCopy, lastLogical int64
	err = f.db.Update(func(tx *bolt.Tx) error {
		meta := tx.Bucket(metaBucket)
		if err := f.claimKey(meta); err != nil {
			return err
		}
		epoch = readUint(meta.Get(epochKey)) + 1
		lastCopy = int64(readUint(meta.Get(lastCopyKey)))
		lastLogical = int64(readUint(meta.Get(lastCopyLogicalKey)))
		return meta.Put(epochKey, writeUint(epoch))
	})
	if err != nil {
		return 0, fmt.Errorf("store: claim: %w", err)
	}
	f.lastCopy, f.lastCopyLogical = lastCopy, lastLogical
	if f.latest != nil && f.latest != handle {
		f.latest.abandoned.Store(true)
	}
	f.latest = handle
	handle.epoch.Store(epoch)
	return epoch, nil
}

// Epoch returns the epoch this handle claimed, or zero before Claim.
func (s *Store) Epoch() uint64 {
	return s.epoch.Load()
}

// Abandoned reports whether a newer claim in this process replaced
// this handle.
func (s *Store) Abandoned() bool {
	return s.abandoned.Load()
}

func readUint(data []byte) uint64 {
	if len(data) != 8 {
		return 0
	}
	return binary.BigEndian.Uint64(data)
}

func writeUint(value uint64) []byte {
	out := make([]byte, 8)
	binary.BigEndian.PutUint64(out, value)
	return out
}

package storage

import "time"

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

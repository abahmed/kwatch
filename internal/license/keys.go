package license

import (
	"crypto/ed25519"
	"maps"
)

// trustedKeys maps a key id (kid) to the public key that verifies licenses
// and leases signed under it. Tests inject their own keys through NewVerifier.
var trustedKeys = map[string]ed25519.PublicKey{
	// Production signing key of the license service at api.kwatch.dev.
	"v1": ed25519.PublicKey{
		0x44, 0x0c, 0x68, 0x1b, 0x7a, 0xc4, 0x07, 0xd9,
		0xdb, 0xc9, 0x6c, 0x3e, 0xda, 0x90, 0x46, 0xe4,
		0xc2, 0xa1, 0x42, 0xfb, 0x14, 0x09, 0x0a, 0xbf,
		0xa4, 0x92, 0xc5, 0x1a, 0x3a, 0xf7, 0xcf, 0x3e,
	},
}

// The second trusted key. The slot is INACTIVE while backupKey is empty:
// nothing signed as "v2" verifies then.
//
// It exists so that a leaked or lost signing key does not need a new
// kwatch on every cluster: the server starts to sign with the other key,
// which every installed kwatch already trusts. To activate it, the owner
// creates an Ed25519 key pair, keeps the private half offline, and puts
// the 32 bytes of the public half here. The server must then use kid
// "v2" for what it signs with that key.
const backupKID = "v2"

var backupKey ed25519.PublicKey

// withBackupKey returns a copy of keys, with backup added when it is set.
func withBackupKey(
	keys map[string]ed25519.PublicKey, backup ed25519.PublicKey,
) map[string]ed25519.PublicKey {
	all := maps.Clone(keys)
	if len(backup) == ed25519.PublicKeySize {
		all[backupKID] = backup
	}
	return all
}

// Verifier verifies keys and leases against a set of trusted public keys.
type Verifier struct {
	keys map[string]ed25519.PublicKey
}

// NewVerifier returns a Verifier trusting a copy of keys.
func NewVerifier(keys map[string]ed25519.PublicKey) *Verifier {
	copied := make(map[string]ed25519.PublicKey, len(keys))
	for kid, key := range keys {
		copied[kid] = key
	}
	return &Verifier{keys: copied}
}

// DefaultVerifier returns a Verifier using the keys compiled into kwatch.
func DefaultVerifier() *Verifier {
	return NewVerifier(withBackupKey(trustedKeys, backupKey))
}

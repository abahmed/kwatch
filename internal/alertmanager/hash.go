package alertmanager

import (
	"crypto/sha256"
	"encoding/hex"
)

// hashHex is the first 8 bytes of the SHA-256 of s, in hex.
func hashHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

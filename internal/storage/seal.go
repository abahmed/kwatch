package storage

import (
	"time"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

// A sealed value keeps the 16-byte timestamp header in plaintext, so the
// compactor reads expiry without the key, and replaces the JSON payload:
//
//	header(16) | 0x00 'E' version | keyID(4) | nonce(12) | ciphertext+tag
//
// JSON never starts with 0x00, so a sealed value is told from a plain one
// by its first payload byte and a file may hold both while it migrates.
// The AEAD authenticates the header, version and key ID, so a changed
// timestamp, expiry or key ID fails to open. Records are not bound to
// their bucket and key.
const (
	sealVersion  = 1
	sealPrefix   = 3 // 0x00 'E' version
	sealKeyIDLen = 4
	sealNonceLen = 12
	sealOverhead = sealPrefix + sealKeyIDLen + sealNonceLen
	// KeySize is the length of a state encryption key.
	KeySize = 32
)

// Errors about the state encryption key. A file with sealed values and
// no usable key must stop the start rather than read as empty.
var (
	ErrEncryptedNoKey = errors.New(
		"state file is encrypted but no encryption key is available")
	ErrWrongKey = errors.New(
		"state file was encrypted with a different key")
	errSealed = errors.New("store: cannot open sealed value")
)

// Cipher seals and opens state values with AES-256-GCM. It is safe for
// concurrent use. Random 96-bit nonces stay safe far beyond the number
// of values a state file ever writes under one key.
type Cipher struct {
	aead cipher.AEAD
	id   uint32
}

// NewCipher returns a Cipher for a 32-byte key.
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("store: key must be %d bytes", KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(append([]byte("kwatch-state-key-id"), key...))
	return &Cipher{aead: aead, id: binary.BigEndian.Uint32(sum[:4])}, nil
}

// KeyID names the key without revealing it.
func (c *Cipher) KeyID() uint32 { return c.id }

func isSealed(data []byte) bool {
	return len(data) > headerSize && data[headerSize] == 0
}

// sealedKeyID reads the key ID of a sealed value.
func sealedKeyID(data []byte) uint32 {
	if len(data) < headerSize+sealPrefix+sealKeyIDLen {
		return 0
	}
	return binary.BigEndian.Uint32(data[headerSize+sealPrefix:])
}

// seal turns a plain value (header plus JSON) into a sealed one.
func (c *Cipher) seal(plain []byte) ([]byte, error) {
	out := make([]byte, 0,
		len(plain)+sealOverhead+c.aead.Overhead())
	out = append(out, plain[:headerSize]...)
	out = append(out, 0, 'E', sealVersion)
	out = binary.BigEndian.AppendUint32(out, c.id)
	nonce := make([]byte, sealNonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out = append(out, nonce...)
	aad := append([]byte(nil), out[:headerSize+sealPrefix+sealKeyIDLen]...)
	return c.aead.Seal(out, nonce, plain[headerSize:], aad), nil
}

// open returns the plain value of a sealed one.
func (c *Cipher) open(data []byte) ([]byte, error) {
	if len(data) < headerSize+sealOverhead+c.aead.Overhead() ||
		data[headerSize+1] != 'E' || data[headerSize+2] != sealVersion {
		return nil, fmt.Errorf("%w: unknown format", errSealed)
	}
	if id := sealedKeyID(data); id != c.id {
		return nil, fmt.Errorf("%w: key %08x, have %08x",
			errSealed, id, c.id)
	}
	aadEnd := headerSize + sealPrefix + sealKeyIDLen
	nonce := data[aadEnd : aadEnd+sealNonceLen]
	body, err := c.aead.Open(nil, nonce, data[aadEnd+sealNonceLen:],
		data[:aadEnd])
	if err != nil {
		return nil, fmt.Errorf("%w: authentication failed", errSealed)
	}
	return append(append([]byte(nil), data[:headerSize]...), body...), nil
}

// sealFrame seals a plain value when the file encrypts.
func (f *file) sealFrame(plain []byte) ([]byte, error) {
	if !f.encrypt || f.cipher == nil {
		return plain, nil
	}
	return f.cipher.seal(plain)
}

// plainFrame returns the plain value of data, opening it when sealed.
func (f *file) plainFrame(data []byte) ([]byte, error) {
	if !isSealed(data) {
		return data, nil
	}
	if f.cipher == nil {
		return nil, fmt.Errorf("%w: no key", errSealed)
	}
	return f.cipher.open(data)
}

// encodeValue encodes and, when the file encrypts, seals a value.
func (f *file) encodeValue(
	value any, written, expires time.Time,
) ([]byte, error) {
	plain, err := encode(value, written, expires)
	if err != nil {
		return nil, err
	}
	return f.sealFrame(plain)
}

// decodeValue is decodeValue for values that may be sealed. A value that
// cannot be opened is corrupt, like one that cannot be parsed.
func (f *file) decodeValue(data []byte, out any) (header, error) {
	plain, err := f.plainFrame(data)
	if err != nil {
		return header{}, fmt.Errorf("%w: %w", errCorrupt, err)
	}
	return decodeValue(plain, out)
}

package storage

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
)

// StreamFormat numbers the stream's layout. A standby and a primary
// with different numbers do not sync.
const StreamFormat = 1

// ErrDamagedFrame means a frame failed its checks. The connection is
// useless after it.
var ErrDamagedFrame = errors.New("store: damaged stream frame")

type kind uint8

const (
	kindHello   kind = iota + 1 // standby: what it holds
	kindWelcome                 // primary: resume or first sync
	kindRefuse                  // primary: no sync, and why
	kindChunk                   // primary: part of a first sync
	kindEnd                     // primary: first sync checksum
	kindChange                  // primary: one committed change
	kindAck                     // standby: what is on its disk
)

// message is one frame's content; each kind uses some of the fields.
type message struct {
	Kind           kind
	Format, Schema uint64
	Term, Number   uint64
	Head           uint64
	Resume, Synced bool
	Reason         string
	Ops            []op
	Bucket         string
	Pairs          []pair
	Sequence       uint64
	Sum            [4]uint64
	Sequences      map[string]uint64
}

// Frame layout: length, payload CRC, header CRC, payload. The header
// has its own so a damaged length is not trusted.
const (
	frameHeader = 12
	maxFrame    = 256 << 20
)

var frameTable = crc32.MakeTable(crc32.Castagnoli)

func writeMessage(w io.Writer, m message) error {
	var buf bytes.Buffer
	buf.Write(make([]byte, frameHeader))
	if err := gob.NewEncoder(&buf).Encode(m); err != nil {
		return fmt.Errorf("store: encode frame: %w", err)
	}
	frame := buf.Bytes()
	payload := frame[frameHeader:]
	if len(payload) > maxFrame {
		return fmt.Errorf("store: frame of %d bytes", len(payload))
	}
	binary.BigEndian.PutUint32(frame, uint32(len(payload)))
	binary.BigEndian.PutUint32(frame[4:],
		crc32.Checksum(payload, frameTable))
	binary.BigEndian.PutUint32(frame[8:],
		crc32.Checksum(frame[:8], frameTable))
	_, err := w.Write(frame)
	return err
}

func readMessage(r io.Reader) (message, error) {
	var m message
	var head [frameHeader]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return m, err
	}
	size := binary.BigEndian.Uint32(head[:])
	if crc32.Checksum(head[:8], frameTable) !=
		binary.BigEndian.Uint32(head[8:]) || size > maxFrame {
		return m, ErrDamagedFrame
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(r, payload); err != nil {
		return m, err
	}
	if crc32.Checksum(payload, frameTable) !=
		binary.BigEndian.Uint32(head[4:]) {
		return m, ErrDamagedFrame
	}
	if err := gob.NewDecoder(bytes.NewReader(payload)).Decode(&m); err != nil {
		return m, fmt.Errorf("%w: %w", ErrDamagedFrame, err)
	}
	return m, nil
}

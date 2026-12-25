package storage

import (
	"bytes"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadMessageRejectsAnyDamagedByte(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, writeMessage(&buf, message{Kind: kindChange,
		Number: 3, Ops: []op{{Kind: opPut, Bucket: "state",
			Key: []byte("k"), Value: []byte("v")}}}))
	frame := buf.Bytes()
	for i := range frame {
		bad := bytes.Clone(frame)
		bad[i] ^= 0x40
		_, err := readMessage(bytes.NewReader(bad))
		assert.ErrorIs(t, err, ErrDamagedFrame, "byte %d", i)
	}
}

func TestDamagedChangeIsNotApplied(t *testing.T) {
	s := openPrimary(t)
	src := newSource(t, s, StreamOptions{})
	f := newFollower(t)
	l := connect(src, f, func(m message, frame []byte) []byte {
		if m.Kind == kindChange {
			frame[len(frame)-1] ^= 1
		}
		return frame
	})
	l.waitSynced(t, 0)
	require.NoError(t, state(s).Put("a", "b"))
	_, followed := l.ends()

	assert.ErrorIs(t, followed, ErrDamagedFrame)
	assert.Zero(t, f.Status().Number)

	l = connect(src, f, nil)
	l.waitSynced(t, src.Head())
	l.stop()
	assert.Zero(t, l.sent[kindChunk], "resumed")
	requireSame(t, s, f)
}

func TestFollowerRejectsBadWelcome(t *testing.T) {
	good := message{Kind: kindWelcome, Format: StreamFormat,
		Schema: SchemaVersion, Term: 4}
	older, format := good, good
	older.Term, format.Format = 2, StreamFormat+1
	tests := map[string]struct {
		welcome message
		want    error
	}{
		"older term":   {older, ErrOldTerm},
		"other format": {format, ErrRefused},
		"no welcome":   {message{Kind: kindEnd}, ErrStream},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFollower(t)
			require.NoError(t, f.seeTerm(3))
			primary, standby := net.Pipe()
			done := make(chan error, 1)
			go func() { done <- f.Follow(t.Context(), standby) }()
			_, err := readMessage(primary)
			require.NoError(t, err)
			require.NoError(t, writeMessage(primary, tc.welcome))
			assert.ErrorIs(t, <-done, tc.want)
		})
	}
}

func TestSourceRefusesOtherFormat(t *testing.T) {
	src := newSource(t, openPrimary(t), StreamOptions{})
	primary, standby := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- src.Serve(t.Context(), primary) }()
	require.NoError(t, writeMessage(standby, message{Kind: kindHello,
		Format: StreamFormat + 1, Schema: SchemaVersion}))
	answer, err := readMessage(standby)
	require.NoError(t, err)
	assert.Equal(t, kindRefuse, answer.Kind)
	assert.ErrorIs(t, <-done, ErrRefused)
}

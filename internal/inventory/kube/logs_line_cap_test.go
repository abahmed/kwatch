package kube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/logclass"
)

// zapContext is the context a structured logger writes between the
// message and the error: long enough to push the error past any cap.
var zapContext = `"service":"api-service","version":"4.2.1",` +
	`"trace_id":"4bf92f3577b34da6a3ce929d0e0e4736",` +
	`"span_id":"00f067aa0ba902b7","request":"` +
	strings.Repeat("r", 400) + `",`

// A long JSON line keeps its level, its message and its error: the
// fields that say what failed come after context fields, and the head of
// the line alone loses them.
func TestLongJSONLineKeepsItsErrorField(t *testing.T) {
	for _, full := range []string{
		`{"level":"error","ts":1735552800.123,"logger":"db.store",` +
			`"caller":"store/postgres.go:88","msg":"opening database",` +
			zapContext + `"error":"pq: password authentication failed ` +
			`for user \"app\"","stacktrace":"main.main\n\t/app/main.go:42"}`,
		`{"@timestamp":"2026-12-30T10:00:00.123Z","log.level":"ERROR",` +
			`"message":"Application run failed",` + zapContext +
			`"error.type":"org.postgresql.util.PSQLException",` +
			`"error.message":"FATAL: password authentication failed ` +
			`for user \"app\""}`,
	} {
		kept := logLines([]byte(full))[0]
		assert.LessOrEqual(t, len(kept), maxLogLine+len("…"))
		assert.Contains(t, kept, "password authentication failed", kept)
		assert.True(t, IsErrorLine(kept), kept)
		fc, _, fok := logclass.Classify(full)
		kc, _, kok := logclass.Classify(kept)
		assert.Equal(t, fc, kc, kept)
		assert.Equal(t, fok, kok, kept)
	}
}

// A long line that is no JSON loses its middle: a nested error says its
// cause at the end.
func TestLongLineKeepsItsEnd(t *testing.T) {
	full := `time="2026-12-30T10:00:00Z" level=fatal msg="unable to start" ` +
		`error="setting up store: running migrations: connecting to ` +
		`postgres://app@db-a.ns-a.svc.cluster.local:5432/app: ` +
		strings.Repeat("failed to connect: ", 30) + `server error ` +
		`(FATAL: password authentication failed (SQLSTATE 28P01))"`
	kept := logLines([]byte(full))[0]
	assert.LessOrEqual(t, len(kept), maxLogLine+len("…"))
	assert.True(t, strings.HasPrefix(kept, `time="2026-12-30T10:00:00Z"`))
	assert.True(t, strings.HasSuffix(kept, `(SQLSTATE 28P01))"`), kept)
}

// A line within the bound is kept as it is, JSON or not.
func TestShortLinesAreKeptWhole(t *testing.T) {
	for _, line := range []string{
		`{"level":"error","msg":"x","service":"api-service"}`,
		"error: " + strings.Repeat("y", 300),
	} {
		assert.Equal(t, line, logLines([]byte(line))[0])
	}
}

// Error lines are grouped by a bounded key, whatever the line's length.
func TestFoldedLineIsBounded(t *testing.T) {
	long := "error: " + strings.Repeat("z", 2*maxLogLine)
	assert.LessOrEqual(t, len(foldLine(long)), maxMessageLength+len("…"))
}

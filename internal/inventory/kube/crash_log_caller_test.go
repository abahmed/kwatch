package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A structured logger writes where it logged from as a "caller" field
// ("store/postgres.go:88"). The line is an error, not a stack frame: it
// is the one quoted.
func TestFirstErrorLineReadsALineWithACallerField(t *testing.T) {
	lines := []string{
		`{"level":"error","ts":1735552800.123,` +
			`"caller":"store/postgres.go:88","msg":"opening database",` +
			`"error":"dial tcp 10.0.0.5:5432: connect: connection refused"}`,
		`{"level":"error","ts":1735552800.123,"caller":"store/db.go:88",` +
			`"msg":"db","error":"dial tcp 10.0.0.5:5432: connect: ` +
			`connection refused"}`,
		`{"level":"fatal","ts":1735552800.123,"caller":"cmd/main.go:41",` +
			`"msg":"cannot start","error":"open /etc/app/config.yaml: ` +
			`no such file or directory"}`,
	}
	for _, line := range lines {
		assert.Equal(t, line, FirstErrorLine([]string{line}), line)
		assert.Equal(t, line, LastFailureLine([]string{line}), line)
	}
}

// Under an error with a trace, a structured line after it is the next
// message, not a frame of the trace.
func TestErrorTraceEndsAtALineWithACallerField(t *testing.T) {
	lines := []string{
		"Java Network Exception:",
		`{"level":"error","caller":"net/dial.go:12","msg":"x"}`,
	}
	assert.Equal(t, lines[1], announced(lines[0], lines[1:]))
	assert.Equal(t, 0, firstComplaint([]string{
		`{"caller":"cfg/load.go:9","msg":"config.yaml not found"}`}))
}

// Source positions that make up a whole line are still frames.
func TestSourcePositionLinesStayFrames(t *testing.T) {
	for _, line := range []string{
		"/usr/local/go/src/runtime/panic.go:1038 +0x215",
		"/app/server.js:12",
		"src/main.rs:7:5",
	} {
		assert.True(t, stackFrame.MatchString(line), line)
	}
}

package kube

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

func TestCallFailureInReadsFailedCalls(t *testing.T) {
	cases := map[string]bool{
		"error: dial tcp 10.0.0.1:8080: i/o timeout":                 true,
		"error: lookup cart on 10.96.0.10:53: read udp: i/o timeout": true,
		"error: connect: connection refused":                         true,
		"error: request took too long, timed out waiting for a lock": false,
		"request failed: redis error: timed out":                     true,
		"error: query failed":                                        false,
		"error: write to /d/f timed out after 75s":                   true,
		"error: fsync of segment 12 took too long":                   true,
		"error: read /var/lib/db/1.sst: input/output error":          true,
		"error: open /data/x: read-only file system":                 true,
		"error: write to /d/f: no space left on device":              false,
		"error: read /d/f: permission denied":                        false,
	}
	for line, want := range cases {
		assert.Equal(t, want, callFailureIn([]string{line}) != "", line)
	}
	proxy := callFailureIn([]string{"2026/12/22 22:45:48 [error] 30#30: " +
		"*1136 connect() failed (111: Connection refused) while " +
		"connecting to upstream, client: 10.244.1.6, server: , request: " +
		"\"GET /api/items HTTP/1.1\", upstream: " +
		"\"http://10.96.29.89:8080/items\", host: \"frontend\""})
	assert.Contains(t, proxy, "Connection refused")
	assert.Contains(t, proxy, "10.96.29.89:8080")
	long := "error: dial tcp: lookup cart " + strings.Repeat("x", 200) +
		": i/o timeout"
	got := callFailureIn([]string{long})
	assert.True(t, strings.HasSuffix(got, "i/o timeout"), got)
}

func callWindows(pattern string) []windowCount {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	var out []windowCount
	for i, c := range pattern {
		w := windowCount{at: t0.Add(time.Duration(i) * 2 * time.Minute)}
		if c == 'x' {
			w.callFailure = "error: dial tcp: i/o timeout"
		}
		markCallRun(out, &w)
		out = append(out, w)
	}
	return out
}

func TestAddCallFailureNeedsACleanStartAndARun(t *testing.T) {
	cases := map[string]bool{
		"...xxx":     true,
		"....xxxx":   true,
		"...x":       false, // too few windows
		"...xx":      true,
		"xx":         false, // too few to say so without a clean window
		"xxxxx":      true,  // from the start: marked as such
		"..xx":       false, // two clean windows need a longer run
		"..xxx":      true,
		".xxx":       true,
		"x..xx":      false,
		"x..xxx":     true,  // once while it started, then a real run
		"x.xxxx":     false, // it came and went before
		"xx..xxxx":   false, // it came and went before
		"...xxx.":    false, // the newest window is clean
		"...x..xxx":  false, // only two clean windows before the run
		"...x...xxx": true,
		"...xxx..x":  false,
	}
	for pattern, want := range cases {
		attrs := map[string]inventory.Value{}
		addCallFailure(attrs, callWindows(pattern))
		_, got := attrs[AttrLogCallLine]
		assert.Equal(t, want, got, pattern)
		_, marked := attrs[AttrLogCallFromStart]
		assert.Equal(t, pattern == "xxxxx", marked, pattern)
	}
}

// A run recognised once stays recognised through the history, which
// holds an hour of windows, until clean windows return.
func TestCallRunOutlastsTheHistoryAndEndsOnRecovery(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	id := inventory.EntityID{Kind: KindDeployment, Namespace: "shop",
		Name: "web"}
	var windows [][]string
	observe := func() map[string]inventory.Value {
		at := t0.Add(time.Duration(len(windows)-1) * logSampleWindow)
		return LogSampleObservation(id, at, windows).Attributes
	}
	windows = append(windows, []string{"info: ok"}, []string{"info: ok"},
		[]string{"info: ok"})
	for range 50 { // 100 minutes of an unbroken outage
		windows = append(windows, []string{
			"error: dial tcp 10.0.0.1:8080: i/o timeout"})
		attrs := observe()
		if len(windows) < 6 {
			continue
		}
		assert.Contains(t, attrs, AttrLogCallLine, len(windows))
	}
	attrs := observe()
	since := attrs[AttrLogCallSince].AsTime()
	assert.True(t, since.Equal(t0.Add(3*logSampleWindow)), since)
	assert.Equal(t, 50.0, callNumber(t, attrs[AttrLogCallSamples]))

	windows = append(windows, []string{"info: ok"})
	assert.NotContains(t, observe(), AttrLogCallLine)
}

func callNumber(t *testing.T, v inventory.Value) float64 {
	t.Helper()
	n, _ := v.AsNumber()
	return n
}

func TestCallFailureInReadsARedisRefusalThatNamesNothing(t *testing.T) {
	for _, line := range []string{
		"ERROR saving cart: OOM command not allowed when used memory " +
			"> 'maxmemory'.",
		"ERROR saving cart: READONLY You can't write against a read " +
			"only replica.",
	} {
		assert.NotEmpty(t, callFailureIn([]string{line}), line)
	}
	for _, line := range []string{
		"FATAL:  sorry, too many clients already",
		"ERROR:  cannot execute INSERT in a read-only transaction",
	} {
		assert.Empty(t, callFailureIn([]string{line}),
			"the database writes it in its own log: "+line)
	}
}

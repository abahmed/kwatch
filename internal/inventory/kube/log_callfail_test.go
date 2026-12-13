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
		"error: query failed":                                        false,
	}
	for line, want := range cases {
		assert.Equal(t, want, callFailureIn([]string{line}) != "", line)
	}
	long := "error: dial tcp: lookup cart " + strings.Repeat("x", 200) +
		": i/o timeout"
	got := callFailureIn([]string{long})
	assert.True(t, strings.HasSuffix(got, "i/o timeout"), got)
}

func TestAddCallFailureNeedsACleanStartAndARun(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	build := func(pattern string) []windowCount {
		var out []windowCount
		for i, c := range pattern {
			w := windowCount{at: t0.Add(time.Duration(i) * 2 * time.Minute)}
			if c == 'x' {
				w.callFailure = "error: dial tcp: i/o timeout"
			}
			out = append(out, w)
		}
		return out
	}
	cases := map[string]bool{
		"..xxx":    true,
		"...xxxx":  true,
		"..xx":     false, // too few windows
		"xxxxx":    false, // failing from the start
		".xxxx":    false, // one clean window is not a baseline
		"..xxx.":   false, // the newest window is clean
		"..x.xxx":  false, // only one clean window before the run
		"..x..xxx": true,
		"..xxx..x": false,
	}
	for pattern, want := range cases {
		attrs := map[string]inventory.Value{}
		addCallFailure(attrs, build(pattern))
		_, got := attrs[AttrLogCallLine]
		assert.Equal(t, want, got, pattern)
	}
}

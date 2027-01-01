package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	exporterTimeout = `2026-12-30T10:00:00Z error ` +
		`exporterhelper/queued_retry.go:183 Exporting failed. rpc error: ` +
		`code = Unavailable desc = connection error: desc = "transport: ` +
		`Error while dialing: dial tcp 10.0.9.9:4317: i/o timeout"`
	dbRefused = `2026-12-30T10:20:00Z ERROR db pool: dial tcp ` +
		`10.96.4.4:5432: connect: connection refused`
)

// callWindows builds n sample windows: exporter(i) adds the exporter
// line, db(i) the database one, logged first.
func callWindows(n int, exporter, db func(i int) bool) [][]string {
	var out [][]string
	for i := range n {
		lines := []string{"INFO handled request"}
		if db(i) {
			lines = append(lines, dbRefused)
		}
		if exporter(i) {
			lines = append(lines, exporterTimeout)
		}
		out = append(out, lines)
	}
	return out
}

// callFindings runs log-calls-failing on a month-old workload whose log
// sample held windows, the last one at t0.
func callFindings(t *testing.T, windows [][]string) []detection.Finding {
	t.Helper()
	workload := newID(kube.KindDeployment, "shop", "web")
	o := kube.LogSampleObservation(workload, t0, windows)
	model := newTestModel()
	attrs := map[string]inventory.Value{
		kube.AttrReplicas:      inventory.Number(2),
		kube.AttrReadyReplicas: inventory.Number(2),
		kube.AttrCreated:       inventory.Time(t0.Add(-30 * 24 * time.Hour)),
	}
	for k, v := range o.Attributes {
		attrs[k] = v
	}
	put(model, workload, t0, attrs)
	return evaluate(LogCallsFailing{}, model, t0.Add(time.Second), workload,
		nil).Findings
}

// window is when the i-th of n windows, the last one at t0, was read.
func window(i, n int) time.Time {
	return t0.Add(-time.Duration(n-1-i) * 2 * time.Minute)
}

// A failing call is told from when it began, whatever other call the
// log has been failing all along or began failing before it.
func TestLogCallsFailingToldApartFromAnotherFailingCall(t *testing.T) {
	never := func(int) bool { return false }
	always := func(int) bool { return true }
	from := func(k int) func(int) bool {
		return func(i int) bool { return i >= k }
	}
	cases := map[string]struct {
		exporter, db func(int) bool
		since        int
	}{
		"database alone":           {never, from(7), 7},
		"chronic exporter":         {always, from(7), 7},
		"exporter from an earlier": {from(3), from(9), 9},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := callFindings(t, callWindows(12, c.exporter, c.db))
			require.Len(t, got, 1)
			assert.True(t, window(c.since, 12).Equal(got[0].Since), "%v",
				got[0].Since)
			assert.Contains(t, got[0].Evidence[0].Value, "5432")
		})
	}
}

// Two failing calls logged in turn in every window are one run: neither
// breaks the other's.
func TestLogCallsFailingRunHoldsWhileAnotherCallInterleaves(t *testing.T) {
	var windows [][]string
	for i := range 12 {
		lines := []string{"INFO handled request"}
		switch {
		case i < 5:
		case i%2 == 0:
			lines = append(lines, dbRefused, exporterTimeout)
		default:
			lines = append(lines, exporterTimeout, dbRefused)
		}
		windows = append(windows, lines)
	}
	got := callFindings(t, windows)
	require.Len(t, got, 1)
	assert.True(t, window(5, 12).Equal(got[0].Since), "%v", got[0].Since)
}

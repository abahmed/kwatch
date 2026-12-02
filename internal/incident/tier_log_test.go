package incident

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/detection/reasons"
)

// tierLines are the logged tier changes.
func tierLines(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, `"incident tier changed"`) {
			lines = append(lines, l)
		}
	}
	return lines
}

// Every tier change of an open incident is logged once, with the tier
// it had, the tier it has and why; no change and a settling incident
// log nothing.
func TestSetTierLogsEveryChange(t *testing.T) {
	out := captureKlog(t)
	m := NewManager(Config{}, nil)
	p := &Incident{ID: "i-1", State: Open, Tier: Notify}
	now := at(time.Hour)

	m.setTier(p, Page, now, "held page released")
	m.setTier(p, Page, now, "unchanged")
	settling := &Incident{ID: "i-2", State: Settling, Tier: Notify}
	m.setTier(settling, Page, now, "settling")
	klog.Flush()

	lines := tierLines(out.String())
	if assert.Len(t, lines, 1) {
		assert.Contains(t, lines[0], `from="notify"`)
		assert.Contains(t, lines[0], `to="page"`)
		assert.Contains(t, lines[0], `why="held page released"`)
		assert.Contains(t, lines[0], `incident="i-1"`)
	}
	assert.Equal(t, Page, p.Tier)
	assert.Equal(t, Page, settling.Tier)
}

// A page that resolves and fails again is lowered to a notification
// by the reopen, and that change is logged like any other.
func TestReopenLogsTierLowered(t *testing.T) {
	r := newRig(t, Config{SeverityByReason: map[string]string{
		reasons.CrashLoopBackOff: "critical"}})
	serviceA := podSig("service-a")
	r.observe(serviceA.Entity)
	failOnce(r, serviceA, 0, 20*time.Minute)
	require.Equal(t, Page, r.only().Tier, "setup: override pages")
	out := captureKlog(t)
	back := r.only().Resolved.Add(37 * time.Minute)
	r.raise(back, serviceA)
	klog.Flush()

	found := false
	for _, l := range tierLines(out.String()) {
		found = found || strings.Contains(l, `why="reopened"`) &&
			strings.Contains(l, `from="page"`) &&
			strings.Contains(l, `to="notify"`)
	}
	assert.True(t, found, "no reopen tier line in %s", out.String())
}

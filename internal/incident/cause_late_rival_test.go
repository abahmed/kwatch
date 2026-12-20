package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// lateRival raises one failure at t0 blamed on a Secret while the
// solver also weighed a node, scoring higher, that began at began.
func lateRival(t *testing.T, began time.Time) *rootcause.CauseRecord {
	t.Helper()
	r := newRig(t, Config{})
	pod := entity(kube.KindPod, "api")
	c := r.cause(pod, entity(kube.KindSecret, "regcred"), "missing")
	c.Raw, c.Confidence = 0.70, 0.9
	r.rule.causes[pod] = c
	r.rule.alternatives = map[inventory.EntityID][]explain.Cause{
		pod: {{Root: entity(kube.KindNode, "n3"), Row: "node-network",
			Raw: 0.95, Confidence: 0.9, Began: began,
			Covers: []inventory.EntityID{pod}}}}

	r.raise(at(0), sig(pod, reasons.CrashLoopBackOff, detection.Warning))
	r.raise(at(time.Hour), sig(pod, reasons.CrashLoopBackOff,
		detection.Warning))

	got := r.only().Cause
	require.NotNil(t, got)
	return got
}

// What began only after the failure was under way cannot be why it
// started: it is no rival.
func TestRivalThatBeganAfterTheFailureIsNotARival(t *testing.T) {
	assert.Nil(t, lateRival(t, at(30*time.Minute)).Rival)
}

// What began with the failure stays a rival.
func TestRivalThatBeganWithTheFailureIsARival(t *testing.T) {
	assert.NotNil(t, lateRival(t, at(0)).Rival)
}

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

// policyRival raises one failure blamed on the policy created first
// while the solver also weighed a second policy, created a minute
// later and scoring higher, whose rules are lateRules.
func policyRival(t *testing.T, lateRules string) *rootcause.CauseRecord {
	t.Helper()
	r := newRig(t, Config{})
	pod := entity(kube.KindPod, "api")
	first := inventory.CoreID(kube.KindNetworkPolicy, "shop", "first")
	second := inventory.CoreID(kube.KindNetworkPolicy, "shop", "second")
	r.setAttrs(first, map[string]inventory.Value{
		kube.AttrPolicyRules: inventory.Text(
			`{"e":true,"out":[{"o":[{"t":"TCP","n":6379}]}]}`)})
	r.setAttrs(second, map[string]inventory.Value{
		kube.AttrPolicyRules: inventory.Text(lateRules)})
	created := func(id inventory.EntityID, at time.Time) []inventory.Change {
		return []inventory.Change{{Entity: id, At: at, Created: true}}
	}
	c := r.cause(pod, first, "the policy blocks it")
	c.Raw, c.Confidence = 0.70, 0.9
	c.Row, c.Changes = "policy-restricts", created(first, at(0))
	r.rule.causes[pod] = c
	r.rule.alternatives = map[inventory.EntityID][]explain.Cause{
		pod: {{Root: second, Row: "policy-restricts", Raw: 0.95,
			Confidence: 0.9, Covers: []inventory.EntityID{pod},
			Changes: created(second, at(time.Minute))}}}

	r.raise(at(2*time.Minute),
		sig(pod, reasons.CrashLoopBackOff, detection.Warning))

	got := r.only().Cause
	require.NotNil(t, got)
	return got
}

// A policy created after another isolated the same pods in the same
// direction only adds allowed traffic: it is no rival of the first.
func TestPolicyAddedAfterIsolationIsNotARival(t *testing.T) {
	got := policyRival(t, `{"e":true,"out":[{"o":[{"t":"UDP","n":53}]}]}`)

	assert.Nil(t, got.Rival)
}

// A later policy that isolates a direction the first left open may
// have cut that traffic off itself: it stays a rival.
func TestLaterPolicyIsolatingAnotherDirectionIsARival(t *testing.T) {
	got := policyRival(t, `{"i":true}`)

	assert.NotNil(t, got.Rival)
}

package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// groupRival raises one failure explained by group while the solver also
// weighed member, which scores higher, and returns the cause kept. link
// relates the member to the group.
func groupRival(
	t *testing.T, group, member inventory.EntityID, related bool,
	link inventory.RelationType,
) *rootcause.CauseRecord {
	t.Helper()
	r := newRig(t, Config{})
	pod := entity(kube.KindPod, "api")
	if related {
		r.relate(member, link, group)
	}
	c := r.cause(pod, group, "the group is failing")
	c.Raw, c.Confidence = 0.70, 0.9
	r.rule.causes[pod] = c
	r.rule.alternatives = map[inventory.EntityID][]explain.Cause{
		pod: {{Root: member, Row: "node-not-ready", Raw: 0.95,
			Confidence: 0.9, Covers: []inventory.EntityID{pod}}}}

	r.raise(at(0), sig(pod, reasons.CrashLoopBackOff, detection.Warning))

	got := r.only().Cause
	require.NotNil(t, got)
	return got
}

// A group and one of its own members are one story: the member is not a
// hedge, however much higher it scores.
func TestMemberOfTheCauseIsNotItsRival(t *testing.T) {
	zone := entity(kube.KindZone, "zone-b")
	node := entity(kube.KindNode, "b1")

	got := groupRival(t, zone, node, true, inventory.PartOf)

	assert.Nil(t, got.Rival)
}

// A node the zone does not hold is another explanation.
func TestUnrelatedNodeIsStillARival(t *testing.T) {
	zone := entity(kube.KindZone, "zone-b")
	node := entity(kube.KindNode, "a1")

	got := groupRival(t, zone, node, false, inventory.PartOf)

	require.NotNil(t, got.Rival)
	assert.Equal(t, node, got.Rival.Root)
}

// Members are what a workload owns, a Service selects, or a zone holds.
func TestIsMemberOfReadsOwnershipSelectionAndPlacement(t *testing.T) {
	r := newRig(t, Config{})
	pod := r.ownedPod("shop", "api")
	svc := inventory.CoreID(kube.KindService, "shop", "api")
	r.selectPod(svc, pod)
	node := entity(kube.KindNode, "b1")
	zone := entity(kube.KindZone, "zone-b")
	r.relate(node, inventory.PartOf, zone)

	assert.True(t, isMemberOf(r.model, pod, svc))
	assert.True(t, isMemberOf(r.model, pod, inventory.CoreID(
		kube.KindDeployment, "shop", "api")))
	assert.True(t, isMemberOf(r.model, node, zone))
	assert.False(t, isMemberOf(r.model, zone, node))
	assert.False(t, isMemberOf(r.model, pod, pod))
}

// A front object and the workload behind its Service are one story: the
// APIService is not a hedge for its own failing backend.
func TestFrontOfTheCauseIsNotItsRival(t *testing.T) {
	r := newRig(t, Config{})
	pod := r.ownedPod("kube-system", "metrics-server")
	backend := inventory.CoreID(kube.KindDeployment, "kube-system",
		"metrics-server")
	svc := inventory.CoreID(kube.KindService, "kube-system",
		"metrics-server")
	front := entity(kube.KindAPIService, "v1beta1.metrics.k8s.io")
	r.selectPod(svc, pod)
	r.relate(front, inventory.Serves, svc)

	assert.True(t, isServedBy(r.model, front, backend))
	assert.False(t, isServedBy(r.model, backend, front))
	assert.False(t, isServedBy(r.model, front, front))
	assert.False(t, isServedBy(r.model, entity(kube.KindAPIService, "other"),
		backend))
}

// A cause kept for the workload behind an APIService is not hedged with
// that APIService, however much higher it scores.
func TestFrontOfTheKeptCauseIsNotAHedge(t *testing.T) {
	r := newRig(t, Config{})
	backendPod := r.ownedPod("kube-system", "metrics-server")
	backend := inventory.CoreID(kube.KindDeployment, "kube-system",
		"metrics-server")
	svc := inventory.CoreID(kube.KindService, "kube-system",
		"metrics-server")
	front := entity(kube.KindAPIService, "v1beta1.metrics.k8s.io")
	r.selectPod(svc, backendPod)
	r.relate(front, inventory.Serves, svc)
	hpa := entity(kube.KindHPA, "shop-service-a")
	c := r.cause(hpa, backend, "the backend is crashing")
	c.Raw, c.Confidence = 0.70, 0.9
	r.rule.causes[hpa] = c
	r.rule.alternatives = map[inventory.EntityID][]explain.Cause{
		hpa: {{Root: front, Row: "metrics-api-down", Raw: 0.95,
			Confidence: 0.9, Covers: []inventory.EntityID{hpa}}}}

	r.raise(at(0), sig(hpa, reasons.FailedGetResourceMetric, detection.Warning))

	got := r.only().Cause
	require.NotNil(t, got)
	assert.Nil(t, got.Rival)
}

// selectPod makes svc select pod by its label, as a Service does.
func (r *rig) selectPod(svc, pod inventory.EntityID) {
	r.setAttrs(svc, map[string]inventory.Value{
		kube.AttrSelector: inventory.Text("app=api")})
	r.setAttrs(pod, map[string]inventory.Value{
		kube.AttrLabels: inventory.Text("app=api")})
}

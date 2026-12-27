package pipeline

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/pipeline/announce"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

const (
	badImage  = "busybox:no-such-tag"
	goodImage = "busybox:1.36"
)

// cartObjects is a single-replica Deployment at image with its
// ReplicaSet and pod. The bad image cannot be pulled.
func cartObjects(
	image, revision string, generation int64, since time.Time,
) (*appsv1.Deployment, *appsv1.ReplicaSet, *corev1.Pod) {
	ready := int32(1)
	if image == badImage {
		ready = 0
	}
	d, rs := deployment("cart")
	one := int32(1)
	d.Generation, d.Status.ObservedGeneration = generation, generation
	d.Spec.Replicas = &one
	d.Spec.Template.Spec.Containers = []corev1.Container{
		{Name: "app", Image: image}}
	d.Status.Replicas, d.Status.UpdatedReplicas = 1, 1
	d.Status.ReadyReplicas, d.Status.AvailableReplicas = ready, ready
	rs.Name = "cart-" + revision
	rs.UID = "cart-rs-" + "0"
	rs.Annotations = map[string]string{
		"deployment.kubernetes.io/revision": revision}
	rs.Spec.Replicas = &one
	rs.Spec.Template.Spec = d.Spec.Template.Spec
	p := pod(rs.Name+"-pod", rs.Name, "n1", ready == 1, since)
	p.Spec.Containers[0].Image = image
	p.Status.ContainerStatuses[0].Image = image
	if image == badImage {
		p.Status.Phase = corev1.PodPending
		p.Status.ContainerStatuses[0].State = corev1.ContainerState{
			Waiting: &corev1.ContainerStateWaiting{
				Reason:  "ImagePullBackOff",
				Message: "Back-off pulling image " + image,
			}}
	}
	return d, rs, p
}

func (h *harness) update(schema kube.Schema, old, new any) {
	h.engine.Submit(context.Background(), kube.NewTranslator(schema).
		Updated(old, new, h.now)...)
}

// A failure repaired after a restart, its pod replaced, leaves the
// restore grace once the model is rebuilt: the incident resolves one
// hold after the repair, not after the upper bound, and the resolve
// says how long it really failed and what the change was.
func TestRestoredIncidentRepairedInGraceResolvesPromptly(t *testing.T) {
	got, repaired := repairAfterRestart(t, 0)
	require.Len(t, got.decisions, 2, "one announcement, one resolve")
	assert.WithinDuration(t, repaired.Add(incident.DefaultHold),
		got.resolved, 15*time.Second)
	assert.Contains(t, got.resolve, "for about three minutes")
	assert.Contains(t, got.resolve, "Fixed by rollout generation 2")
}

// A kind still unsynced holds the grace past the repair: the resolve
// comes late, but its duration ends when the failure did.
func TestLateResolveCountsTheFailureToTheRepair(t *testing.T) {
	got, repaired := repairAfterRestart(t, 9*time.Minute)
	assert.True(t, got.resolved.After(repaired.Add(6*time.Minute)))
	assert.Contains(t, got.resolve, "for about three minutes")
	assert.Contains(t, got.resolve, "Fixed by rollout generation 2")
}

type repairResult struct {
	decisions []incident.Decision
	resolved  time.Time
	resolve   string
}

// repairAfterRestart restarts kwatch on a failing cart and repairs it
// inside the restore grace. Deployments cannot be verified for blind
// after the start.
func repairAfterRestart(
	t *testing.T, blind time.Duration,
) (repairResult, time.Time) {
	t.Helper()
	start := time.Date(2026, 12, 27, 10, 9, 25, 0, time.UTC)
	old := newHarness(t, start)
	d, rs, p := cartObjects(badImage, "1", 1, start)
	p.CreationTimestamp = metav1.NewTime(start)
	old.add(kube.NodeSchema{}, node("n1", time.Time{}))
	old.add(kube.DeploymentSchema(), d)
	old.add(kube.ReplicaSetSchema(), rs)
	old.add(kube.PodSchema{}, p)
	old.run(start.Add(18*time.Second), time.Second)
	records := old.engine.deps.Incidents.Export()
	require.Len(t, records, 1)

	store := &memStore{records: records,
		startup: &announce.StartupState{}}
	restarted := start.Add(19 * time.Second)
	// Watching is wired as in app.
	var h *harness
	now := func() time.Time { return h.now }
	h = newHarnessWith(t, restarted, func(d *Dependencies) {
		d.Store = store
		detectors := d.Detectors
		d.Incidents = incident.NewManager(incident.Config{
			IDNonce: harnessNonce, Watching: detectors.Watching,
			Verifiable: func(kind inventory.Kind) bool {
				return kind != kube.KindDeployment ||
					!now().Before(start.Add(blind))
			},
		}, explain.NewSolver())
	})
	require.NoError(t, h.engine.restore())
	h.add(kube.NodeSchema{}, node("n1", time.Time{}))
	h.add(kube.DeploymentSchema(), d)
	h.add(kube.ReplicaSetSchema(), rs)
	h.add(kube.PodSchema{}, p)
	h.engine.reconcileDowntime()

	repaired := start.Add(152 * time.Second)
	h.run(repaired, time.Second)
	d2, rs2, p2 := cartObjects(goodImage, "2", 2, h.now)
	rs2.UID, p2.UID = "cart-rs-2", "cart-pod-2"
	p2.CreationTimestamp = metav1.NewTime(h.now)
	h.update(kube.DeploymentSchema(), d, d2)
	h.add(kube.ReplicaSetSchema(), rs2)
	h.add(kube.PodSchema{}, p2)
	h.run(h.now.Add(time.Second), time.Second)
	leaving := p.DeepCopy()
	leaving.DeletionTimestamp = &metav1.Time{Time: h.now}
	leaving.ResourceVersion = "2"
	h.update(kube.PodSchema{}, p, leaving)
	h.run(h.now.Add(time.Second), time.Second)
	h.engine.Submit(context.Background(), kube.NewTranslator(
		kube.PodSchema{}).Deleted(leaving, h.now)...)
	zero := rs.DeepCopy()
	none := int32(0)
	zero.Spec.Replicas = &none
	h.update(kube.ReplicaSetSchema(), rs, zero)

	h.run(repaired.Add(12*time.Minute), time.Second)
	got := h.engine.Incidents()
	require.Len(t, got, 1)
	require.Equal(t, incident.Resolved, got[0].State)
	last := h.messages[len(h.messages)-1]
	return repairResult{decisions: h.decisions, resolved: got[0].Resolved,
		resolve: strings.Join(last.Lines, " ")}, repaired
}

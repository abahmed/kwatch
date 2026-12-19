package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// preemptPod records that by ("namespace/name") preempted pod at.
func preemptPod(f *fixture, pod inventory.EntityID, by string,
	at time.Time) {
	f.findings[pod] = append(f.findings[pod], detection.Finding{
		Entity: pod, Reason: "PodPreempted",
		Mode: detection.ModePreempted, Health: degradedH,
		Since: at, Summary: "preempted",
		Evidence: []detection.Evidence{{
			Label: detection.EvidencePreemptor, Value: by}},
	})
}

// renderPreemptedByWorker builds importer preempting a worker pod at
// workerAt and a worker pod preempting a render pod at t0+3m. It
// returns the render victim.
func renderPreemptedByWorker(f *fixture,
	workerAt time.Time) inventory.EntityID {
	preemptedWorkers(f, 0)
	f.workload("media", "render", 2)
	worker := inventory.CoreID(kube.KindPod, "shop", "worker-1-0")
	preemptPod(f, worker, "batch/importer-1-0", workerAt)
	render := inventory.CoreID(kube.KindPod, "media", "render-1-0")
	preemptPod(f, render, "shop/worker-1-2", t0.Add(3*time.Minute))
	return render
}

// A preemptor whose own pods were preempted first is a step of a chain:
// the cause is the workload that began it.
func TestPreemptionChainBlamesTheFirstPreemptor(t *testing.T) {
	f := newFixture(t)
	render := renderPreemptedByWorker(f, t0.Add(2*time.Minute))

	requireCause(t, f.explain(), render, "deployment/batch/importer")
}

// A preemption of the preemptor's pods after it preempted is no step of
// the chain: the preemptor stays the cause.
func TestPreemptionOfThePreemptorLaterIsNoChain(t *testing.T) {
	f := newFixture(t)
	render := renderPreemptedByWorker(f, t0.Add(4*time.Minute))

	requireCause(t, f.explain(), render, "deployment/shop/worker")
}

// Two workloads that preempted each other at the same time end the walk
// instead of looping.
func TestPreemptionChainStopsAtACycle(t *testing.T) {
	f := newFixture(t)
	render := renderPreemptedByWorker(f, t0.Add(2*time.Minute))
	importer := inventory.CoreID(kube.KindPod, "batch", "importer-1-0")
	preemptPod(f, importer, "shop/worker-1-1",
		t0.Add(2*time.Minute))

	c, ok := f.explain().CauseOf(render)
	if !ok || c.Row != RowPreemptor {
		t.Fatalf("cause = %+v, want a preemptor", c)
	}
}

// agedOutVictim stands for the worker pod whose preemption finding has
// aged out: only its DisruptionTarget condition, saying message, is
// left.
func agedOutVictim(f *fixture, message string) {
	worker := inventory.CoreID(kube.KindPod, "shop", "worker-1-0")
	delete(f.findings, worker)
	key := kube.ConditionKey("DisruptionTarget")
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: worker,
		Attributes: map[string]inventory.Value{
			key + kube.AttrConditionReason: inventory.Text(
				reasonPreemptedByScheduler),
			key + kube.AttrConditionMessage: inventory.Text(message),
			key + kube.AttrConditionSince: inventory.Time(
				t0.Add(2 * time.Minute)),
		}})
}

// A preemption whose finding has aged out still links the chain: the
// preempted pod keeps the scheduler's words in its DisruptionTarget
// condition.
func TestPreemptionChainReadsTheConditionOfAnAgedOutVictim(t *testing.T) {
	f := newFixture(t)
	render := renderPreemptedByWorker(f, t0.Add(2*time.Minute))
	agedOutVictim(f, "batch/importer-1-0: preempting to accommodate a "+
		"higher priority pod")

	requireCause(t, f.explain(), render, "deployment/batch/importer")
}

// A condition that does not say who took the pod's place links nothing.
func TestPreemptionChainNeedsTheSchedulerToNameThePreemptor(t *testing.T) {
	f := newFixture(t)
	render := renderPreemptedByWorker(f, t0.Add(2*time.Minute))
	agedOutVictim(f, "batch/importer-1-0")

	requireCause(t, f.explain(), render, "deployment/shop/worker")
}

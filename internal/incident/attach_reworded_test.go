package incident

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The init container of service-a waits for model-builder, whose pod
// cannot pull its image, and is told in model-builder's incident. Then
// it exits and waits out its back-off: the same container fails in
// other words, and no rule names model-builder between two waits. It
// stays in model-builder's incident, and the note of the words that
// ended does not read as a recovery.
func TestRewordedFailureStaysWithTheRootThatStillFails(t *testing.T) {
	r := newRig(t, Config{})
	pod, _ := workload(r, "service-a")
	container := inventory.CoreID(kube.KindContainer, "shop",
		pod.Name+"/fetch-model")
	r.relate(container, inventory.PartOf, pod)
	pulling, builder := workload(r, "model-builder")
	r.cause(container, pulling, "model-builder cannot pull its image")
	wait := sig(container, "InitContainerWaiting", detection.Warning)
	r.raise(at(0), sig(pulling, reasons.ImagePullBackOff,
		detection.Warning), wait)
	r.tick(at(DefaultSettle))

	delete(r.rule.causes, container)
	crash := sig(container, reasons.CrashLoopBackOff, detection.Warning)
	delete(r.active, wait.Key())
	r.active[crash.Key()] = crash
	r.m.Apply(r.snapshot(at(DefaultSettle+time.Minute)), nil,
		[]detection.Transition{{Kind: detection.Cleared, Finding: wait},
			{Kind: detection.Raised, Finding: crash}})

	got := r.ofMember(crash)
	if got.Root != builder {
		t.Fatalf("the reworded failure left model-builder for %s",
			got.Root)
	}
	for _, e := range got.Timeline {
		if strings.HasPrefix(e.Text, RecoveredPrefix) && !e.StillFailing {
			t.Fatalf("a failure that goes on is noted as recovered: %s",
				e.Text)
		}
	}
}

// The only pod of warehouse crash-loops and its incident was told. Its
// Service then reports no ready endpoints with no cause of its own: the
// empty endpoints are warehouse's failure, not a second incident.
func TestServiceOfAToldWorkloadJoinsItsIncident(t *testing.T) {
	r := newRig(t, Config{})
	pod, deploy := workload(r, "warehouse")
	service := entity(kube.KindService, "warehouse")
	r.observeAttrs(deploy, map[string]string{
		kube.AttrTemplateLabels: "app=warehouse"})
	r.observeAttrs(service, map[string]string{
		kube.AttrSelector: "app=warehouse"})
	r.raise(at(0), sig(pod, reasons.CrashLoopBackOff, detection.Warning))
	r.tick(at(DefaultSettle))

	empty := sig(service, "ServiceNoEndpoints", detection.Warning)
	empty.Mode = detection.ModeNoEndpoints
	r.raise(at(DefaultSettle+time.Minute), empty)

	if got := r.ofMember(empty); got.Root != deploy {
		t.Fatalf("the Service opened its own incident at %s", got.Root)
	}
}

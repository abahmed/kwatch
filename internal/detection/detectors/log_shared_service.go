package detectors

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	// sharedErrorWindows is how many log samples in a row must hold
	// errors, with none clean, before a new backend counts as failing.
	sharedErrorWindows = 2
	// sharedNewcomer is how young the workload's oldest pod must be.
	sharedNewcomer = 6 * time.Hour
)

// SharedServiceErrors detects a new workload whose pods carry the labels
// of a Service another workload already serves, so the Service sends it a
// share of the requests, while its log has reported errors in every
// sample since it started. Its pods are Ready, so Kubernetes and the
// Service see nothing wrong: only some of the requests fail. A canary
// that logs no errors is the same picture and stays quiet.
type SharedServiceErrors struct{}

// Name implements detection.Detector.
func (SharedServiceErrors) Name() string { return "shared-service-errors" }

// Kinds implements detection.Detector.
func (SharedServiceErrors) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindDeployment, kube.KindStatefulSet,
		kube.KindDaemonSet}
}

// Detect implements detection.Detector.
func (SharedServiceErrors) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	windows, _ := number(e, kube.AttrLogErrorWindows)
	line := text(e, kube.AttrLogTopLine)
	if windows < sharedErrorWindows || line == "" || !servingFully(e) ||
		ctx.Model == nil {
		return nil
	}
	pods := kube.OwnedPods(ctx.Model, e.ID)
	started, ok := oldestPod(ctx.Model, pods)
	if !ok || ctx.Now.Sub(started) > sharedNewcomer {
		return nil
	}
	service, peer, ok := sharedService(ctx.Model, e.ID, pods, started)
	if !ok {
		return nil
	}
	return []detection.Finding{{
		Reason: reasons.SharedServiceErrors, Severity: detection.Warning,
		Since: started,
		Summary: "answers part of the requests to service " + service.Name +
			" and has logged errors since it started",
		Evidence: []detection.Evidence{
			{Label: detection.EvidenceSharedService, Value: service.Name},
			{Label: detection.EvidenceSharedPeer, Value: string(peer.Kind) +
				" " + peer.Name},
			{Label: detection.EvidenceSharedSelector,
				Value: attributeText(ctx.Model, service, kube.AttrSelector)},
			{Label: detection.EvidenceLogLine, Value: line},
		},
	}}
}

// sharedService finds a Service that selects a pod of the workload and a
// pod of another one that was there first and logs no errors now.
func sharedService(
	r inventory.Reader, self inventory.EntityID,
	pods []inventory.EntityID, started time.Time,
) (service, peer inventory.EntityID, ok bool) {
	if len(pods) == 0 {
		return service, peer, false
	}
	for _, svc := range kube.SelectingServices(r, pods[0]) {
		for _, pod := range kube.SelectedPodsOf(r, svc) {
			owner := topOwner(r, pod)
			if owner == self || owner == pod {
				continue
			}
			since, known := oldestPod(r, []inventory.EntityID{pod})
			errors, sampled := r.Attribute(owner, kube.AttrLogErrors)
			count, _ := errors.Value.AsNumber()
			if known && since.Before(started) && sampled && count == 0 {
				return svc, owner, true
			}
		}
	}
	return service, peer, false
}

// topOwner follows the owners of id up to the workload.
func topOwner(r inventory.Reader, id inventory.EntityID) inventory.EntityID {
	for range 4 {
		owner, ok := inventory.Owner(r, id)
		if !ok {
			break
		}
		id = owner
	}
	return id
}

// oldestPod is when the first of the pods was created.
func oldestPod(
	r inventory.Reader, pods []inventory.EntityID,
) (time.Time, bool) {
	var oldest time.Time
	for _, pod := range pods {
		created, ok := r.Attribute(pod, kube.AttrCreated)
		if !ok {
			continue
		}
		at := created.Value.AsTime()
		if !at.IsZero() && (oldest.IsZero() || at.Before(oldest)) {
			oldest = at
		}
	}
	return oldest, !oldest.IsZero()
}

func attributeText(
	r inventory.Reader, id inventory.EntityID, name string,
) string {
	value, _ := r.Attribute(id, name)
	return value.Value.AsText()
}

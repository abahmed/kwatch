package explain

import (
	"slices"

	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// LinkDeploys links the release that deploys the effect to it: a Helm
// release and the workloads its marks name (inventory.DeployedBy).
const LinkDeploys LinkType = "deploys"

// LinkAwaits links a release that failed to a pod it waited for.
const LinkAwaits LinkType = "awaits"

// helmReleaseModes are the modes of a release whose latest revision
// failed or hangs.
var helmReleaseModes = []detection.Mode{
	detection.ModeHelmReleaseFailed, detection.ModeHelmReleaseStuck}

// deployedFailures are the failures of a workload, or of its pods, that
// a release that went wrong can leave behind: pods that do not run,
// objects the controller cannot create and rollouts that stop.
var deployedFailures = append(append([]detection.Mode{
	detection.ModeRolloutStuck, detection.ModeUnavailable,
	detection.ModeStatefulSetRolloutStuck, detection.ModeJobFailed},
	podFailures...), configModes...)

// helmRows blame a Helm release whose latest revision failed or hangs
// for the failing workloads it deploys. Only a failure that began after
// the revision did is explained (outsideRelease), and the release stays
// a suspect unless the workloads' changes name it (releaseUnclaimed).
var helmRows = []Row{
	{
		Name:  RuleHelmReleaseFailed,
		Cause: Side{Kind: kube.KindHelmRelease, Modes: helmReleaseModes},
		Link:  LinkDeploys,
		Effect: Side{Kind: AnyKind, Modes: deployedFailures,
			NotModes: helmReleaseModes},
		// Above rollout (0.7): a revision Helm could not finish
		// explains the rollout it made, and undoing the release, not
		// the rollout alone, keeps Helm's history true.
		Prior: 0.8,
	},
	{
		// Helm gave up waiting for pods that never got to run: the
		// release failed because of them, not they because of it.
		Name: RuleHelmReleaseWaited,
		Cause: Side{Kind: kube.KindPod,
			Modes: []detection.Mode{detection.ModePending}},
		Link:   LinkAwaits,
		Effect: Side{Kind: kube.KindHelmRelease, Modes: helmReleaseModes},
		Prior:  0.8,
	},
}

// awaitedHops lead from a release that failed or hangs to the pods of its
// workloads that have not started: helm install --wait gives up on them.
// Pods that started waiting after the release failed are left out.
func (v *view) awaitedHops(release inventory.EntityID) []hop {
	if release.Kind != kube.KindHelmRelease ||
		!v.hasMode(release, helmReleaseModes) {
		return nil
	}
	failed := v.earliestSince([]inventory.EntityID{release})
	var out []hop
	for _, workload := range v.s.Model.Related(
		release, inventory.DeployedBy, inventory.Incoming,
	) {
		for _, pod := range rootcause.OwnedPods(v.s.Model, workload) {
			v.gate(release, pod)
			if !v.hasMode(pod, []detection.Mode{detection.ModePending}) ||
				v.containersFail(pod) {
				continue
			}
			waited := v.podMade(pod)
			if failed.ok && waited.ok && !waited.t.After(failed.t) {
				out = append(out, hop{link: LinkAwaits, to: pod})
			}
		}
	}
	return out
}

// releaseHops lead from a workload to the release that deploys it, only
// while the release has failed or hangs: a healthy release is not
// walked, so it is never listed among what was checked. Neither is one
// that only gave up waiting for pods (awaitedHops).
func (v *view) releaseHops(id inventory.EntityID) []hop {
	var out []hop
	for _, release := range v.s.Model.Related(
		id, inventory.DeployedBy, inventory.Outgoing,
	) {
		if release.Kind != kube.KindHelmRelease ||
			release.Namespace != id.Namespace {
			continue
		}
		v.gate(id, release)
		if v.hasMode(release, helmReleaseModes) &&
			len(v.awaitedHops(release)) == 0 {
			out = append(out, hop{link: LinkDeploys, to: release})
		}
	}
	return out
}

// outsideRelease reports a failure that did not begin in the causal
// window of the revision the release hop blames. What already failed
// when the install, upgrade or rollback began was not broken by it and
// fails the same way without it; what began failing long after it did
// (a revision that failed months ago) has another cause.
func (v *view) outsideRelease(r reach, effect inventory.EntityID) bool {
	if r.link != LinkDeploys {
		return false
	}
	began := v.revisionBegan(r.id)
	start := v.earliestSince([]inventory.EntityID{effect})
	if start.ok && v.observedAtStart(start.t) {
		// It was failing when kwatch began to look, so that moment does
		// not date it; the pod it is in does, at the earliest.
		start = v.podMade(effect)
	}
	if !began.ok || !start.ok {
		return false
	}
	return start.t.Before(began.t.Add(-TemporalSlack)) ||
		start.t.After(began.t.Add(v.s.window()))
}

// releaseChangedNothing reports a release hop to a failure whose
// workload, and every object of the release its pods use, is unchanged
// since the revision began, and whose pod is older than it: a revision
// that failed on a hook or a timeout without touching them did not
// break what they do. A failure begun after it fails for its own
// reason.
func (v *view) releaseChangedNothing(
	r reach, effect inventory.EntityID,
) bool {
	if r.link != LinkDeploys {
		return false
	}
	from := v.since
	if began := v.revisionBegan(r.id); began.ok {
		from = began.t.Add(-TemporalSlack)
	}
	if made := v.podMade(effect); made.ok && !made.t.Before(from) {
		return false
	}
	unit := effect
	if pod, ok := v.podOf(effect); ok {
		unit = pod
	}
	used := v.releaseObjectsUsed(r.id, unit)
	used = append(used, rootcause.TopOwner(v.s.Model, unit))
	for _, id := range used {
		for _, change := range v.historyOf(id) {
			if !change.At.Before(from) && !v.labelEdit(change) {
				return false
			}
		}
	}
	return true
}

// releaseObjectsUsed are the objects the release deploys that unit, or
// the workload it is of, references or mounts.
func (v *view) releaseObjectsUsed(
	release, unit inventory.EntityID,
) []inventory.EntityID {
	deployed := v.s.Model.Related(release, inventory.DeployedBy,
		inventory.Incoming)
	var out []inventory.EntityID
	for _, from := range []inventory.EntityID{unit,
		rootcause.TopOwner(v.s.Model, unit)} {
		for _, rel := range []inventory.RelationType{
			inventory.References, inventory.Mounts} {
			for _, id := range v.s.Model.Related(from, rel,
				inventory.Outgoing) {
				if slices.Contains(deployed, id) {
					out = append(out, id)
				}
			}
		}
	}
	return out
}

// podMade is when the pod of effect was created.
func (v *view) podMade(effect inventory.EntityID) timeValue {
	pod, ok := v.podOf(effect)
	if !ok {
		return timeValue{}
	}
	e, _ := v.s.Model.Entity(pod)
	made, ok := attrTime(e, kube.AttrCreated)
	return timeValue{t: made, ok: ok}
}

// revisionBegan is when the release's latest revision began: when Helm
// stored it, else when it got its status.
func (v *view) revisionBegan(release inventory.EntityID) timeValue {
	for _, name := range []string{
		kube.AttrHelmRevisionCreated, kube.AttrHelmStatusSince,
	} {
		a, ok := v.s.Model.Attribute(release, name)
		if t := a.Value.AsTime(); ok && !t.IsZero() {
			return timeValue{t: t, ok: true}
		}
	}
	return timeValue{}
}

// releaseUnclaimed reports a Helm release blamed for failures of which
// no workload's change names it as its app: the marks alone tie them.
func (v *view) releaseUnclaimed(c *candidate) bool {
	effects := c.others()
	if c.id.Kind != kube.KindHelmRelease || len(effects) == 0 {
		return false
	}
	for _, effect := range effects {
		unit := effect
		if pod, ok := v.podOf(effect); ok {
			unit = pod
		}
		for _, change := range v.changesOf(
			rootcause.TopOwner(v.s.Model, unit)) {
			if helmAppOf(change) == c.id {
				return false
			}
		}
	}
	return true
}

// helmAppOf is the Helm release a change's app names ("helm/<release>"
// or "helm/<namespace>/<release>"); the zero ID for any other app.
func helmAppOf(change inventory.Change) inventory.EntityID {
	tool, release, _ := strings.Cut(change.App, "/")
	if tool != "helm" || release == "" {
		return inventory.EntityID{}
	}
	space := change.Entity.Namespace
	if s, r, ok := strings.Cut(release, "/"); ok {
		space, release = s, r
	}
	return kube.HelmReleaseID(space, release)
}

// containersFail reports a pod with a container that fails by itself: it
// cannot pull its image or it crashes. Such a pod does not merely wait.
func (v *view) containersFail(pod inventory.EntityID) bool {
	for _, id := range v.s.Model.Related(
		pod, inventory.PartOf, inventory.Incoming,
	) {
		if slices.ContainsFunc(v.s.Findings[id], unhealthy) {
			return true
		}
	}
	return false
}

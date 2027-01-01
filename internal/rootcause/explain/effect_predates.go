package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// TemporalVetoMargin is how long before a cause began the failure a row
// matched it to may already have been going on before the cause may not
// explain it at all. It is far above what detectors wait before they
// raise a cause's finding (a Deployment's progress deadline is ten
// minutes by default, a metric window fifteen) and twice the causal
// window: a failure that began that long before its cause showed any
// fault or change did not wait for it. TemporalExclusion, the shorter
// margin of a whole zone or pool, judges the effect's workload instead.
const TemporalVetoMargin = time.Hour

// matchRefusal is why a cause a row matched to effect may not explain
// it, or "" when it may (outsideRelease, effectPredates). A cause inside
// effect's own workload (Row.Inside: an init container, a sidecar) is
// not timed against it: a pod and its containers date their findings
// differently (a Pending pod from its creation, its init container from
// its newest state), so a newer start says nothing about which began
// first.
func (v *view) matchRefusal(
	r reach, effect inventory.EntityID, match rowMatch,
) string {
	switch {
	case v.outsideRelease(r, effect):
		return "it began failing outside the window of the release"
	case v.releaseChangedNothing(r, effect):
		return "the release changed nothing " + effect.String() +
			" runs or uses"
	case match.row.Name == RuleCertificateExpired &&
		v.failedBeforeExpiry(r.id, effect):
		return effect.String() + " began to fail before it expired"
	case match.row.Name == RuleRegistryRefuses &&
		v.repositoryRefused(effect, r.id.Name):
		return "it refuses one repository, which may be the " +
			"repository's or the login's"
	case v.claimNotWhyItEnds(r.id, effect, match):
		return effect.String() + " ran and ended with no error " +
			"about the claim"
	case v.boundClaimWaits(r.id, match):
		return "it is bound to its volume"
	case v.crSummarizesPods(r.id, effect, match):
		return "its condition reports the pods it runs, which " +
			"failed first"
	case !match.row.Inside &&
		v.effectPredates(r.id, effect, match.row.Effect):
		return "it began long after " + effect.String() +
			" was already failing"
	}
	return ""
}

// effectPredates reports that effect failed, in every way the row's
// effect side accepts, more than TemporalVetoMargin before cause began
// to fail or changed: a cause cannot begin after its effect. Both times
// must come from the cluster or be seen live; a time stamped when
// kwatch began or resynced says only when kwatch heard of it.
func (v *view) effectPredates(
	cause, effect inventory.EntityID, side Side,
) bool {
	effects := []inventory.EntityID{effect}
	if cause.Kind == kindClusterDNS && v.lookupsNamedServices(effects) {
		// Its probe came after the lookups it failed (scoreTemporal).
		return false
	}
	failed, ok := v.sideSince(effect, side)
	if !ok || v.observedAtStart(failed) {
		return false
	}
	began := v.startOf(cause)
	if onset := v.workloadOnset(cause); onset.ok {
		began = began.earlier(onset.t)
	}
	return began.ok && !v.observedAtStart(began.t) &&
		began.t.After(failed.Add(TemporalVetoMargin))
}

// sideSince is when the newest unhealthy finding of id that side
// accepts began. It is not known when id has none, or one without a
// start.
func (v *view) sideSince(
	id inventory.EntityID, side Side,
) (time.Time, bool) {
	var latest time.Time
	for _, f := range v.s.Findings[id] {
		if !unhealthy(f) || !side.acceptsMode(
			modeHealth{mode: f.Mode, health: f.Health}) {
			continue
		}
		if f.Since.IsZero() {
			return time.Time{}, false
		}
		if f.Since.After(latest) {
			latest = f.Since
		}
	}
	return latest, !latest.IsZero()
}

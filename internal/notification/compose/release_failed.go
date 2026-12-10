package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
)

// stuckMarker ends the start of every stuck-rollout summary ("Rollout is
// stuck: …", "Rollout to revision r is stuck: …"); the lead says what
// follows it as the reason of a failed release.
const stuckMarker = " is stuck: "

// stuckRollout is the incident member that says the workload's rollout
// stopped (a Deployment's missed progress deadline, a StatefulSet or
// DaemonSet that stopped moving) for the workload the message is about.
func stuckRollout(
	f caseFacts, otherCause bool,
) (detection.Finding, bool) {
	if !f.ok || (!otherCause && blamesAnother(f)) {
		return detection.Finding{}, false
	}
	for _, m := range f.members {
		mode := findingMode(m)
		if incident.IsWorkload(m.Entity.Kind) &&
			(mode.Within(detection.ModeRolloutStuck) ||
				mode.Within(detection.ModeStatefulSetRolloutStuck)) {
			return m, true
		}
	}
	return detection.Finding{}, false
}

// releaseFailedLead words a rollout that stopped, whatever kind of
// workload it is: "The release of ledger in shop failed: new pods did
// not become available within the progress deadline". It wins over the
// leads about the pods once the rollout is stuck, so the same incident's
// message changes its title instead of a second one being sent. The
// cause engine's reason follows as the cause line.
func releaseFailedLead(f caseFacts) (string, bool) {
	// A first message keeps the lead of what the evidence names (a
	// finalizer, a missing Secret) unless the rollout itself leads.
	mode := findingMode(f.lead)
	if !f.ok || !mode.Within(detection.ModeRolloutStuck) &&
		!mode.Within(detection.ModeStatefulSetRolloutStuck) {
		return "", false
	}
	return releaseFailedText(f, false)
}

// releaseFailedText is the lead; otherCause also words it when the
// cause is another object (an update that changes the title, the cause
// line follows it).
func releaseFailedText(f caseFacts, otherCause bool) (string, bool) {
	stuck, ok := stuckRollout(f, otherCause)
	if !ok {
		return "", false
	}
	text := "The release of " + f.leadName(stuck.Entity) + " failed"
	_, reason, found := strings.Cut(strings.TrimSpace(stuck.Summary),
		stuckMarker)
	if !found || reason == "" {
		return text, true
	}
	return text + ": " + lowerFirst(strings.TrimSuffix(reason, ".")), true
}

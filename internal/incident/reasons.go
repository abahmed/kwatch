package incident

import "strings"

// Reason says why a decision was made. Renderers and the audit trail
// switch on the declared values; resolve reasons also carry a duration
// ("healthy for 5m0s"), which is why this is a string type.
type Reason string

// Decision reasons that renderers and audits distinguish. Add every new
// one to AllReasons: a compose test fails until compose handles it.
const (
	// ReasonSettled is the announcement of an incident that finished
	// collecting its first findings.
	ReasonSettled Reason = "settled"
	// ReasonCauseRevised is an update whose incident moved to a new root.
	ReasonCauseRevised Reason = "cause revised"
	// ReasonMaterialChange is an update because the incident's
	// fingerprint changed: new members, a new impact.
	ReasonMaterialChange Reason = "material change"
	// ReasonFlapping is the update that says an open incident keeps
	// failing and recovering.
	ReasonFlapping Reason = "flapping"
	// ReasonSuperseded closes an incident whose members now belong to
	// another announced incident.
	ReasonSuperseded Reason = "superseded by revised cause"
	// ReasonTierLowered is the update that lowers the alert of an
	// incident that paged once the previous version serves again
	// (easePage). It goes to the providers that keep alerts by key only:
	// chat is not told of a lowering.
	ReasonTierLowered Reason = "tier lowered"
	// ReasonIntroduced is the first own message of an incident that a
	// roll-up or a namespace outage only named: once its investigation
	// is in, it says the incident in full, with what was read, as an
	// announcement would have (introduce.go).
	ReasonIntroduced Reason = "introduced"
	// ReasonFixConfirmed is the quiet follow-up of a told recovery that
	// stayed healthy for ConfirmWindow (TakeConfirmed). It goes to the
	// incident's own chat thread only, never as a message of its own.
	ReasonFixConfirmed Reason = "fix confirmed"
)

// ReasonRecoveredUnheard closes the pager alert of an incident that paged
// while its announcement was held, and recovered before it was restored
// and settled again. Like the "healthy for" reasons it is not in
// AllReasons: the message it makes is a paging-only resolve.
const ReasonRecoveredUnheard Reason = "recovered before it was announced"

// StoppedTrackingPrefix starts the resolve reason of an incident that
// ended at its StillBrokenMax cap while its workload was still short
// of replicas. The reason names the cap and says the coverage check
// carries on, since "healthy" would be false (see stoppedTracking).
const StoppedTrackingPrefix = "stopped tracking after "

// StoppedTracking reports a resolve reason of an incident kwatch
// stopped watching at a cap (StoppedTrackingPrefix) instead of seeing
// it recover; StillCrashing, one of those held by a container that
// kept crashing (StillCrashingNote). Readers of a stored reason, such
// as the timeline note of a resolve, share these.
func StoppedTracking(why Reason) bool {
	return strings.HasPrefix(string(why), StoppedTrackingPrefix)
}

// StillCrashing reports a StoppedTracking reason held by a container
// that kept crashing.
func StillCrashing(why Reason) bool {
	return StoppedTracking(why) &&
		strings.HasSuffix(string(why), StillCrashingNote)
}

// ReasonDeletedWhileFailing closes an incident whose failing object was
// deleted before it recovered: the resolve says it was deleted, never
// that it is healthy. Like the "healthy for" reasons it is a resolve
// reason, so it is not in AllReasons.
const ReasonDeletedWhileFailing Reason = "deleted while failing"

// ReasonApart closes an incident whose last failures left it for causes
// of their own while they still failed (Moved.Apart): its story is
// over and nothing recovered, so the resolve says where they went and
// never that anything is healthy. Like the "healthy for" reasons it is
// a resolve reason, so it is not in AllReasons.
const ReasonApart Reason = "its failures now have their own causes"

// AllReasons lists every fixed reason, for tests that check a consumer
// handles each one. Resolve reasons that carry a duration are not fixed.
var AllReasons = []Reason{
	ReasonSettled, ReasonCauseRevised, ReasonMaterialChange,
	ReasonFlapping, ReasonSuperseded, ReasonReminder,
	ReasonFixAttempt, ReasonFixStillFailing, ReasonFailingAgain,
	ReasonAcknowledged, ReasonAckRemoved, ReasonTierLowered,
	ReasonFixConfirmed, ReasonStillReturning,
}

// RecoveredPrefix starts the timeline note of a member that recovered;
// composers read it to tell recoveries from new failures.
const RecoveredPrefix = "recovered: "

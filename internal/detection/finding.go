package detection

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Severity is a detector's hint of how serious a finding is. The policy
// layer decides the final tier from severity and impact.
type Severity uint8

// Severities, from least to most serious.
const (
	Info Severity = iota + 1
	Warning
	Critical
)

// Finding is one abnormal condition of one entity.
type Finding struct {
	Entity   inventory.EntityID
	Reason   string
	Severity Severity
	// Health is how the entity is doing given this finding. Classify
	// derives it from Severity unless the detector set it.
	Health Health
	// Mode is a short, stable failure identity such as "CrashLoop" or
	// "MemoryPressure". Classify derives it from Reason unless the
	// detector set a finer one. The tracker compares it, not Summary.
	Mode Mode
	// Since is when the condition started, as reported by Kubernetes when
	// available, otherwise when it was first detected.
	Since time.Time
	// Clearing is when the condition stopped holding, for a finding its
	// detector keeps through a hold before ending it (a node stall stays
	// reported until its reading stayed low for a while). The failure
	// ended then, not when the hold did. Zero while the condition holds.
	Clearing time.Time `json:",omitzero"`
	// Summary is a short, human sentence describing the condition.
	Summary string
	// Evidence holds the observations that support the finding, already redacted.
	Evidence []Evidence
	// Symptom marks conditions that are consequences by construction, such
	// as a Service without endpoints. They never become a root on their own
	// when a cause can be found.
	Symptom bool
	// Advisory marks a configuration risk, not a failure: a workload
	// with no readiness probe, a single replica, an image tag that can
	// change. It never produces a message of its own, not even a digest
	// line (docs/production-goals.md): it is context inside the
	// incident of a real failure of the same workload, is never a
	// failure to explain nor a cause, and only adds a consequence to a
	// failure it made worse.
	Advisory bool `json:",omitempty"`
	// Normal says how the finding compares with the workload's own
	// learned normal. Zero means it was not compared. The policy layer
	// demotes a Usual finding to the digest, and does not let an
	// Unusual one be written off as routine.
	Normal Normality `json:",omitempty"`
	// Place is the setting this failure comes from, when it is one
	// (a memory limit a container reached). Nil when the failure is not
	// a setting. See Place.
	Place *Place `json:",omitempty"`
	// Leftover is the absent backend this finding was left behind by,
	// when it is one: the Service of a removed or scaled-to-zero
	// operator that its webhooks still call. Set only on findings that
	// are low on their own (an expired certificate nothing uses, a
	// deletion stuck on its finalizer, a parked workload). Findings
	// that share one are one incident rooted at it. Zero otherwise.
	Leftover inventory.EntityID `json:",omitzero"`
	// Subject is the other object this finding is about when its entity
	// holds several (the backend Service of one webhook among the
	// configuration's many). Keeping drops a kept finding whose subject
	// has a fresh finding of the same detector. Zero when the finding is
	// about the entity alone. It lives only in the tracker.
	Subject inventory.EntityID `json:"-"`
	// Detector is the Name of the detector that raised the finding; the
	// registry sets it. When that detector panics later, the findings it
	// raised before are kept (see Evaluation.Keeping). It lives only
	// in the tracker and is never persisted.
	Detector string `json:"-"`
}

// EvidenceUsedBy labels evidence that names an object using the finding's
// entity, valued "kind/name" (an Ingress that terminates TLS with a
// Secret).
const EvidenceUsedBy = "used by"

// Key identifies a finding across evaluations.
func (s Finding) Key() Key {
	return Key{Entity: s.Entity, Reason: s.Reason}
}

// Key identifies one finding of one entity.
type Key struct {
	Entity inventory.EntityID
	Reason string
}

// Evidence is one supporting observation.
type Evidence struct {
	Label string
	Value string
}

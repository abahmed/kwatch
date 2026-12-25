package rootcause

import "github.com/abahmed/kwatch/internal/inventory"

// Proof is one piece of evidence for or against a cause: one scorer's
// contribution (explain.Contribution) as an incident keeps it.
type Proof struct {
	// Code says what the evidence is. Writers word it from Code and the
	// numbers below; a proof without a code, such as one written by
	// hand, is shown as its Text.
	Code ProofCode `json:",omitempty"`
	// Count and Total are the numbers the code counts, as in "Count of
	// Total dependents fail". Codes without numbers leave them zero.
	Count int `json:",omitempty"`
	Total int `json:",omitempty"`
	// Fields are the field paths a ProofChanged change touched.
	Fields []string `json:",omitempty"`
	// Edits are what a ProofNewRevisionFails revision changed in its pod
	// template compared with the previous revision, likeliest culprit
	// first; Count is the revision number. Values are already redacted.
	Edits []inventory.FieldChange `json:",omitempty"`
	// Text is explain's own wording, for traces and audit.
	Text   string
	Weight float64
	// Supports is true for evidence for the cause, false against it.
	Supports bool
}

// ProofCode names one kind of evidence a scorer gives. The values are
// stable: incidents persist them.
type ProofCode string

// Proof codes, by the scorer that gives them.
const (
	// ProofBeganBefore: the cause began before the failures (temporal).
	ProofBeganBefore ProofCode = "began-before"
	// ProofBeganAfter: the cause began well after the failures.
	ProofBeganAfter ProofCode = "began-after"
	// ProofDependentsFail: Count of the cause's Total dependents fail
	// (coverage).
	ProofDependentsFail ProofCode = "dependents-fail"
	// ProofOwnErrors: all Total dependents of a workload blamed for
	// itself fail, each quoting its own error (self-quoted).
	ProofOwnErrors ProofCode = "own-errors"
	// ProofNoHealthyPeer: no healthy node outside a zone or pool to
	// compare with (exclusivity veto).
	ProofNoHealthyPeer ProofCode = "no-healthy-peer"
	// ProofSiblingsFail: replicas that do not depend on the cause fail
	// too (exclusivity).
	ProofSiblingsFail ProofCode = "siblings-fail"
	// ProofSiblingsHealthy: replicas that do not depend on the cause are
	// healthy (exclusivity).
	ProofSiblingsHealthy ProofCode = "siblings-healthy"
	// ProofNothingUpstream: nothing a workload blamed for itself depends
	// on explains its failures (exclusivity).
	ProofNothingUpstream ProofCode = "nothing-upstream"
	// ProofErrorsName: the errors of Count of Total failures name the
	// cause (specificity).
	ProofErrorsName ProofCode = "errors-name"
	// ProofCreated: the cause was created shortly before (change).
	ProofCreated ProofCode = "created"
	// ProofChanged: the cause changed shortly before; Fields lists what
	// changed, when known (change).
	ProofChanged ProofCode = "changed"
	// ProofRevertRecovered: reverting the cause's change brought its
	// dependents back (outcome).
	ProofRevertRecovered ProofCode = "revert-recovered"
	// ProofFailedAfterChange: the dependents failed soon after the cause
	// changed (outcome).
	ProofFailedAfterChange ProofCode = "failed-after-change"
	// ProofNewRevisionFails: only the new revision of a rollout fails
	// (revision).
	ProofNewRevisionFails ProofCode = "new-revision-fails"
	// ProofEveryRevisionFails: every revision of a rollout fails alike
	// (revision).
	ProofEveryRevisionFails ProofCode = "every-revision-fails"
	// ProofWorkloadsMeet: the failures of Count workloads meet at the
	// cause (shared).
	ProofWorkloadsMeet ProofCode = "workloads-meet"
	// ProofCoOnset: Count workloads began failing within Total seconds of
	// each other (co-onset).
	ProofCoOnset ProofCode = "co-onset"
	// ProofBlastOverlap: Count of the Total failing pods in the cause's
	// namespace are downstream of the changed cause (blast overlap).
	ProofBlastOverlap ProofCode = "blast-overlap"
	// ProofOneWorkload: only one workload fails behind a shared cause
	// (shared).
	ProofOneWorkload ProofCode = "one-workload"
	// ProofFillsDisks: the pods of a workload hold most of the disk in use
	// on each of Count nodes whose disk is short (shared).
	ProofFillsDisks ProofCode = "fills-disks"
	// ProofExhaustsMemory: the kernel killed the process of a workload
	// for memory on each of Count nodes (shared).
	ProofExhaustsMemory ProofCode = "exhausts-memory"
	// ProofBaseline: the cause deviates Count percent from its learned
	// baseline (baseline).
	ProofBaseline ProofCode = "baseline"
	// ProofMissingCall: the pods call a Service that does not exist;
	// Count is the port their configuration names (0 when none) and
	// Fields holds the name of a very close existing Service, if any
	// (missing call).
	ProofMissingCall ProofCode = "missing-call"
	// ProofNamesMissingService: the change made the pods call a Service
	// that does not exist. Fields holds the missing name, its namespace
	// and the existing Service the setting named before.
	ProofNamesMissingService ProofCode = "names-missing-service"
	// ProofOwnDNS: the change gave the pods their own resolver settings
	// and their lookups fail. Fields holds the name and namespace of the
	// existing Service the error names, if any.
	ProofOwnDNS ProofCode = "own-dns"
	// ProofPartlyLoaded: Count of the workload's pods started since the
	// config was edited and read the new content, Total still run the
	// old. Fields holds the name of a pod that read it.
	ProofPartlyLoaded ProofCode = "partly-loaded"
	// ProofCallerWaits: a workload fails because the Service it calls has
	// no ready pod, for want of an object. Fields holds the caller, the
	// Service, and the kind and name of what its pods wait for.
	ProofCallerWaits ProofCode = "caller-waits"
	// ProofPortNotServed: the workload's failed calls go to a Service on
	// port Count, which the Service does not have. Fields holds the
	// Service and the ports it has.
	ProofPortNotServed ProofCode = "port-not-served"
	// ProofVolumeDenied: the program was denied a file on its volume.
	// Fields holds where it is mounted and as whom the container runs.
	ProofVolumeDenied ProofCode = "volume-denied"
	// ProofCalleeReady: the Service whose calls a policy blocks has ready
	// endpoints, so it is not down. Fields holds its name.
	ProofCalleeReady ProofCode = "callee-ready"
	// ProofLimitHit: the container's memory use reached Count percent of
	// its limit (limit hit).
	ProofLimitHit ProofCode = "limit-hit"
	// ProofRootObserved: the cause has no finding, change or other proof
	// of its own, so the record keeps what kwatch saw of the root: the
	// mode that matched the row, or the root's own symptom, in Fields. A
	// note: it is not worded and never counts as corroboration.
	ProofRootObserved ProofCode = "root-observed"
	// ProofErrorFits: the errors describe a kind of failure that the
	// cause's kind of object produces (error class).
	ProofErrorFits ProofCode = "error-fits"
	// ProofErrorMisfits: the errors describe a kind of failure that the
	// cause's kind of object does not produce.
	ProofErrorMisfits ProofCode = "error-misfits"
	// ProofCorrelated: evidence that reads one fact was capped.
	ProofCorrelated ProofCode = "correlated"
	// ProofDoubtfulData: some of the data is doubtful; Text says what
	// (quality).
	ProofDoubtfulData ProofCode = "doubtful-data"
	// ProofNamedLikeHandler: the workloads in Fields ("deployment
	// ns/name") are named like the controller of a finalizer's API
	// group, but nothing confirms that they serve it. It is a note, not
	// evidence: it never changes a score (finalizer).
	ProofNamedLikeHandler ProofCode = "named-like-handler"
)

// ProofAddressNotStated says Count workloads, named in Fields, fail the
// same way as the callers of an endpoint, but their errors only say what
// kind of service they cannot reach. A note: it never moves a score.
const ProofAddressNotStated ProofCode = "address-not-stated"

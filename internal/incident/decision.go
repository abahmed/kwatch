package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Action is what a decision asks delivery to do.
type Action uint8

// Actions.
const (
	Announce Action = iota + 1
	Update
	Resolve
)

// Facts are the data a message quotes beyond the incident itself. The
// pipeline fills them when it sends a decision, and compose reads them
// as data: it never reads the model.
type Facts struct {
	// Output holds application output gathered by investigation after the
	// decision, already redacted. Empty when none was needed or found.
	Output []string
	// Evidence holds the facts investigation found, already redacted.
	// Writers quote them as proof. Empty when none were found.
	Evidence []Fact
	// Report is every section investigation read, for the dashboard,
	// and Correlation what kwatch concluded across them. Compose reads
	// Report only to know which read-only steps were already taken and
	// Correlation to confirm the cause; neither is quoted whole.
	Report      []Section
	Correlation *Correlation
	// Changes are the latest changes in the root's namespace, newest
	// first, set for an incident without a cause (see RecentChanges).
	Changes []inventory.Change
	// ChangesRead says the change history was read for Changes, so an
	// empty list means nothing changed nearby, not that kwatch could
	// not tell.
	ChangesRead bool
	// Window is the stretch between the root's last healthy mark and the
	// first failure, with the changes recorded inside it; nil unless
	// both times are known and something changed (see WindowOf).
	Window *HealthWindow
	// KindNames are the API's spellings of the custom kinds in the
	// incident ("DatadogAgent" for the kind "datadogagent"), read from
	// the entities' kind.name attribute so a message names a custom
	// resource the way its CRD does.
	KindNames map[inventory.Kind]string
	// Reach is where users reach what the incident affects: the hosts
	// and paths of the Ingresses and routes that lead to it, worst
	// first, at most MaxReach. Empty when none was found.
	Reach []Reach
	// Cause is what looking at the stated cause again found when the
	// incident resolved; set on a resolve only.
	Cause CauseState
	// Wake is the cluster wake-up the problem began in or right after,
	// set on an announcement; nil when there was none.
	Wake *WakeContext
	// Grouping says what ties the members of a grouped incident
	// together (GroupingOf), Split what its failing replicas share
	// that the healthy ones do not (ReplicaSplitOf), and Users whether
	// users reach what fails (UsersOf). Set on an announcement or an
	// update; each is nil when it says nothing. Compose puts them in
	// the structured evidence only: no message sentence reads them.
	Grouping *Grouping
	Split    *ReplicaSplit
	Users    *Users
	// Replicas is how many replicas the root workload has ready, set
	// on an announcement or an update; nil when unknown or none is
	// short (ReplicaCountOf).
	Replicas *ReplicaCount
	// Worked are the workloads of the incident that did work since they
	// were created (WorkedBefore), so no message says they never did.
	Worked map[inventory.EntityID]bool
	// Release is what the root workload measures since its last release
	// beside what it did before; nil when nothing rose.
	Release *ReleaseNumbers
	// ClaimQuota is the storage quota over the missing claim that caused
	// the incident; nil otherwise.
	ClaimQuota *ClaimQuota
	// TestPod marks an incident whose root is a Pod labelled as a test
	// (kube.TestPodLabel): the installer runs one to check the channel.
	TestPod bool
	// HeldBack is what held the incident back after people were told
	// about it (a silence, maintenance, an acknowledgement), set on a
	// resolve only; nil when nothing did.
	HeldBack *HeldBack
}

// WakeContext is a cluster wake-up, as a message mentions it: the
// workloads that started from zero replicas, the first and latest start,
// and whether it is still going on.
type WakeContext struct {
	Started  int
	From, To time.Time
	Ongoing  bool
}

// Decision is one message-worthy transition.
type Decision struct {
	Action   Action
	Incident Incident
	// Reason explains why this decision was made, for the audit trail.
	Reason Reason
	// Facts is what the pipeline gathered for the writer after the
	// decision. The writer reads Facts, never the model.
	Facts Facts
	// PagedAlready marks an announcement whose paging alert an earlier
	// paging-only message already opened (a namespace outage hold paged
	// it, then released it as not an outage). It goes to chat only, so
	// the pagers are not told twice.
	PagedAlready bool
	// Unannounced marks a resolve of an incident whose announcement never
	// reached people (a restart lost it while held) but whose page did
	// reach the pagers. It closes that alert and goes to the pagers alone.
	Unannounced bool
	// Handover marks the resolve of a restored incident whose failures
	// another incident took over. Chat hears it as a reply in the old
	// thread, since the restart left that thread open.
	Handover bool
	// Thread marks a decision of a digest-tier incident that fell from a
	// louder tier after people were told in its own thread. The cause
	// update and the resolve belong to that thread, not to a digest.
	Thread bool
	// AsAnnounced marks the resolve of an incident that only a listing
	// (the startup summary, a roll-up) announced and that never spoke
	// on its own. People know it by the subject the listing named, so
	// the resolve names that subject even if the root moved since, and
	// the root it ended on only as the last one affected.
	AsAnnounced bool
	// SubjectFailing marks the resolve of an incident whose subject
	// still fails under a root of its own: its failures moved there.
	// The resolve must not say the subject is healthy again.
	SubjectFailing bool
	// KeepsComingBack marks the one update that tells the thread the
	// incident keeps coming back (see recurring.go). It is the last
	// message its returns send on their own.
	KeepsComingBack bool
	// Recurring marks every decision of an incident that keeps coming
	// back, the one above included: its returns are short updates of
	// the thread, listed by the digest (see Decision.RecurringReturn).
	Recurring bool
}

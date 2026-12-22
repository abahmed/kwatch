package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// State flags of an Incident: who sets each, who clears it, what it means.
// The delivery-facing ones live in Delivery and Pending (flags.go) and
// change only through their methods.
//
//	Delivery.paged        MarkPaged on any own message; ClosePage on a
//	                      resolve sent to pagers. Alert open at pagers.
//	Delivery.pageHeld     HoldAtNotify (holdRepeatedPage, reopen); never
//	                      cleared. A repeated page notifies instead.
//	Delivery.rolledUp     MarkRolledUp; never cleared. A roll-up carried
//	                      it, so more failing pods are news.
//	Delivery.sentTier,
//	sentGrowth            RecordSent in decide, replaced by the next one:
//	                      what people were last told.
//	Delivery.lastMaterial MarkMaterial; spaces material updates.
//	Pending.reopenedAt    ScheduleReopenUpdate (reopen); ClearReopen
//	                      (reopenUpdate, resolve). "failing again" is due.
//	Pending.revised       MarkRevised (cause revision); ClearRevised
//	                      (revisedStep). Say "cause revised" once.
//	decided               set by decide, replaced by the next one.
//	refingerprint (Manager): restored incidents adopting a fingerprint.

// Incident is one root cause and everything it explains.
type Incident struct {
	// ID is opaque and never changes, so delivery keeps one conversation
	// per incident; a revised cause moves it to a new root under it.
	ID   string
	Root inventory.EntityID
	// Previous is the ID of the resolved incident this one repeats.
	Previous string
	Cause    *rootcause.CauseRecord
	// PreviousServes: the previous version serves while the new rollout
	// fails (serving_ease.go). Recomputed.
	PreviousServes bool
	// Serving are the Services and Ingresses of Impact that still answer
	// from ready pods which are not part of the failure. Recomputed.
	Serving []inventory.EntityID
	// CauseUnclear is set when no cause reached the confidence floor
	// although something outside the root's own workload was considered
	// and dropped: the failure could have an upstream cause kwatch could
	// not confirm. It stays set until a cause is found, so every message
	// says the cause is not clear. A root with nothing upstream to weigh
	// (a node that stopped reporting) is not unclear.
	CauseUnclear bool
	// Checked lists the kinds of objects upstream of the failures that
	// were reached and found healthy and unchanged when no cause was
	// found: "node", "image", "configmap". A message says so instead of
	// leaving the reader with no cause at all. Sorted, without repeats.
	Checked []string
	// Considered: the other causes weighed for the latest placement,
	// best first, as "root (row, confidence"). Audit log only.
	Considered []string
	// held is a cause held back for an unreadable kind; never stated.
	held *heldCause
	// Unverified names what root-cause rules could not check because
	// kwatch cannot see it ("secrets in service-c"); every message says so.
	Unverified []string
	// ProCause: an analysis the edition withholds would explain the
	// incident, so a Community message says Pro found a cause. Not
	// persisted.
	ProCause bool
	// Members are the findings this incident explains, keyed by finding key.
	Members map[detection.Key]detection.Finding
	// Merged lists the roots of the other node, zone or pool failures
	// that joined this incident while it settled: one outage, one
	// incident. Empty for every other incident.
	Merged []inventory.EntityID
	Impact []inventory.EntityID
	Tier   Tier
	State  State

	Opened          time.Time
	Announced       time.Time
	RecoveringSince time.Time
	Resolved        time.Time
	// Cycles records when the incident recovered, for flap detection.
	Cycles []time.Time
	// Occurrences records when the incident opened, across resolves, so a
	// routine (same time every day) is recognised.
	Occurrences []time.Time
	// Mode is the failure mode of the root's finding, such as "CrashLoop".
	Mode detection.Mode
	// Fix is how this incident ended, judged when it resolved.
	Fix Fix
	// FixedBy is the change that most likely fixed the incident, found
	// when it resolved. Nil when nothing changed. It is not persisted:
	// only the resolve message reads it.
	FixedBy *inventory.Change
	// Recovery is how the incident ended: the change its recovery
	// followed and whether it held (recovery.go). Persisted.
	Recovery Recovery
	// Attempt is the latest change to the root's workload, or to a
	// ConfigMap or Secret it uses, made while the incident was open:
	// someone trying to fix it. Nil when none. It is not persisted.
	Attempt *inventory.Change
	// History holds the earlier resolved occurrences of this root, oldest
	// first, with how each ended.
	History []Occurrence

	// Revision counts announced messages; Digest fingerprints the last
	// announced content so unchanged content is never re-sent. Revision
	// never decreases for one incident, across restarts.
	Revision int
	Digest   string
	// AlertKey is the stable identity paging systems deduplicate on. It
	// is derived from the root and the failure mode when the incident is
	// first announced, never from the ID's random nonce, so after a
	// store reset the same failing root finds, updates and resolves its
	// old open alert. It then stays fixed, even when the cause is
	// revised, so one alert follows the incident to its resolve.
	AlertKey string
	Timeline []Event
	// Facts are captured log lines and investigation output, already
	// redacted, that the detail page quotes. Persisted so a restart does
	// not lose them. Bounded in size and count by the saver.
	Facts []string
	// Headline is the plain-language title of the last message sent
	// about the incident, in the composer's wording. Empty until then.
	Headline string
	// Problem is the stable headline of what is failing (problem.go),
	// written when the incident opens and when the problem changes,
	// never from an update, a recovery or a move. Persisted. Problem is
	// bounded for lists; ProblemFull is the same title uncut.
	Problem, ProblemFull string
	// problemKey is what Problem was written for; see problemKey.
	problemKey string
	// titleSubject is the object Problem leads with, while it is part
	// of the incident (problem_subject.go). Persisted.
	titleSubject inventory.EntityID
	// DocsLink is the configured runbook link the last message named,
	// empty when none was configured.
	DocsLink string
	// Likely is the sentence of a cause read from the last error line,
	// empty when the incident has none. Persisted.
	Likely string
	// Steps are what the last message told the reader to do, already
	// redacted. Persisted.
	Steps []FixStep
	// Evidence is the full report of the last investigation, for the
	// dashboard, and Correlation what kwatch concluded from it. Both are
	// redacted and bounded by investigate's report caps. They are kept
	// in memory only, never persisted: a restart investigates again.
	Evidence    []Section
	Correlation *Correlation
	// Alerts are the Alertmanager alerts attached to the incident, and
	// FromAlert marks one an alert opened (alerts.go). Persisted.
	Alerts    []AlertEvidence
	FromAlert bool
	// AnnouncedRoute is how the first announcement was routed to
	// providers; nil until then, and for incidents announced by an older
	// kwatch. Persisted. Delivery routes the resolve with it (see
	// route.go).
	AnnouncedRoute *AnnouncedRoute
	// Reported is how many entries at the start of Timeline the previous
	// delivered message already covered. ReportedKnown is false when that
	// is unknown, for example after a restart. A decision carries the
	// values from before itself, so an update can name everything newer.
	// Snapshot sets both; they are not persisted.
	Reported      int
	ReportedKnown bool
	// sent tracks Reported by counting entries rather than by time, so
	// entries noted in the same second are never lost (see report.go).
	sent sentMark

	// Scope remembers whether the announcement reached people, so its
	// updates and resolve follow it even when no finding is left to judge.
	Scope Scope
	// heldForData: the latest tick held a resolve; not persisted.
	heldForData bool
	// heldSince starts the bounded hold for missing data (HeldMax);
	// persisted.
	heldSince time.Time
	// Held marks an announcement collected for the startup summary and
	// not yet handed to delivery.
	Held bool
	// SupersededBy is the ID of the incident that took over every member
	// after a cause revision. The incident closes without claiming
	// recovery.
	SupersededBy string
	// Subject is the entity the first message was about, which a resolve
	// names again even when no member is left to lead it. Zero when it
	// is unknown (an older record).
	Subject inventory.EntityID
	// Removed lists the root and Subject deleted while the incident was
	// open, NamespaceRemoved says the root's namespace was, and
	// DeletedFailing is the failing object deleted before it recovered
	// (deleted_failing.go). Set at the resolve, which then says
	// "deleted", not "healthy again"; not persisted.
	Removed          []inventory.EntityID
	NamespaceRemoved bool
	DeletedFailing   inventory.EntityID
	// SupersededRoot is the root of that incident, so the closing message
	// can name it. It is not persisted: the message is written at once.
	SupersededRoot inventory.EntityID
	// Moved links the incidents moved into one another (moved.go).
	Moved Moved
	// Reminded is the last "still open"; Reminders counts them since news.
	Reminded  time.Time
	Reminders int
	// DigestedAt is when a digest last listed this incident; zero when
	// none did. A recurrence reads it through History (see
	// DigestWorthy).
	DigestedAt time.Time
	// Owner is who the incident belongs to, as of the latest decision;
	// see owner.go. Routing reads it. Not persisted: AnnouncedRoute is.
	Owner string
	// Owners and Spaces are who a cluster-scoped incident reaches (see
	// reachOf); Owners is Owner alone when the root is namespaced.
	// Routing reads them. Not persisted, like Owner.
	Owners, Spaces []string
	// Ack is the acknowledgement on the root or a member, nil when there
	// is none (see ack.go). Persisted.
	Ack *Ack
	// Delivery is what people were told and where it reached (see
	// flags.go). Pending is follow-up work the thread is owed.
	Delivery Delivery
	Pending  Pending
	// Journal is what the dashboard shows of the incident's life:
	// containers, changes, state changes and timers (journal.go).
	Journal Journal
	// CausedBy are the live incidents this one is caused by, and
	// Causing the ones it causes (see relations.go); at most
	// maxRelated each. The manager fills them on the copies it hands
	// out; they are not persisted.
	CausedBy, Causing []Related
	// Radius is how far the incident reaches now (radius.go); the
	// journal keeps its widest. Belongs is the workload each of its
	// objects is part of (belongs.go). Both follow the impact and are
	// not persisted.
	Radius  Radius
	Belongs Belongs

	// decided is the set of failure findings at the latest decision, so
	// a later re-blaming of the same failures can be told from news.
	// It is replaced, never changed, so snapshots may share it. Not
	// persisted: without it nothing is damped.
	decided map[detection.Key]struct{}
	// RepeatCount is how many times, this one included, the failure
	// came back in its run of returns: the times people were told of
	// at its latest reopen (repeatTimes), and each return since, told
	// or silent inside its resolve hold (heldReturn); zero when it
	// never reopened. It only grows. Writers read it, with
	// LatestRepeatWindow, instead of the timeline note.
	RepeatCount int
	// ackIgnored are the objects whose ack annotation is older than the
	// incident (ack_stale.go). Replaced, never changed. ackAll: too
	// many to list, so every annotation older than it counts as known.
	ackIgnored []inventory.EntityID
	ackAll     bool
	// attemptLate records that the thread already said the incident
	// still fails FixWatch after Attempt.
	attemptLate bool
	// attemptSeen is a fix attempt observed but not yet told. Apply
	// records it when the change arrives; attemptUpdate tells it on the
	// first tick no earlier step ends, then moves it to Attempt. Not
	// persisted: the change history still holds the change.
	attemptSeen *inventory.Change
	// movedTo lists the roots members left for since people last heard
	// about the incident. When they all went to one place the story
	// moved there; when they dispersed, the story is over.
	movedTo []inventory.EntityID
	// recoveredHere records that a failure recovered while a member,
	// not by moving: an untold incident with one settled on its own.
	recoveredHere bool
	// formerRoot is the root the incident was moved away from by its
	// latest cause revision, and rerootedAt is when; see retakeFormer.
	// pastRoots are every root it left (past_roots.go).
	formerRoot inventory.EntityID
	rerootedAt time.Time
	pastRoots  []inventory.EntityID
	// rootReasons are the root's own finding reasons ever seen in this
	// incident. The fingerprint reads them, so a crash loop whose pods
	// come up and fall over again, toggling the workload's own
	// conditions, is not a stream of "material changes" (restatedOnce).
	rootReasons map[string]bool
	// causeFindings are the "entity=reason" pairs of the cause's root
	// findings ever seen. The fingerprint reads them, so a finding that
	// ages out of the cause is not a "material change". Not persisted:
	// a restored incident adopts its fingerprint.
	causeFindings map[string]struct{}
	// causes keeps a flip-flopping cause from being news (cause_told.go).
	causes causeMemory
	// causeFlips are the cause switches noted lately (cause_set.go).
	// Not persisted: a restart notes each switch once more.
	causeFlips []causeFlip
	// toldRootSeen is when the root of the cause told last was last seen
	// failing (cause_sticky.go). Not persisted.
	toldRootSeen time.Time
	// causeWhy is why the cause was replaced last, and when (CauseWhy).
	// Not persisted.
	causeWhy   string
	causeWhyAt time.Time
	// impactPeak is the largest impact size seen. The fingerprint reads it,
	// so impact that shrinks while failures churn is not news.
	impactPeak int
	// modes is every failure mode its members had (modes.go).
	modes map[detection.Mode]struct{}
	// stagePeak is the worst stage the members reached; the fingerprint
	// reads it, so a crash loop that begins after the announcement is
	// one update (see worsen.go).
	stagePeak stage
	// persistent marks a failure that outlasted the boot window while a
	// member crash-looped or the workload had nothing ready: known and
	// rhythmic demotion no longer applies. Not persisted; the next tick
	// judges it again.
	persistent bool
	// causeChain records that the cause blames another object of the
	// root's own workload chain (a pod, a Service, a ReplicaSet). The
	// reasoning flips between those for the very same failures, so the
	// fingerprint does not read which one.
	causeChain bool
	// bootedAt is when this run first ticked a restored incident; see
	// bootStart. Zero for incidents opened by this run.
	bootedAt time.Time
	// quiet: resolveQuietly closed it without a message (in memory).
	quiet bool
	// updateHeld marks a material-change update that is waiting for its
	// investigation, and prevDigest is the fingerprint before it. While
	// the update is held the record keeps prevDigest, so a restart that
	// loses the held update still sees the change as news.
	updateHeld bool
	prevDigest string
	// restored marks an incident loaded from the state file; only such
	// incidents wait out the restore grace. rejoined marks one a failure
	// joined again in this run (handover.go).
	restored, rejoined bool
	// marks are the incident's persisted marks (persist_marks.go).
	marks Marks
	// restoredTier is the tier of the saved record: a rise above it is
	// news adoptedFingerprint must not swallow (see toldTier).
	restoredTier Tier
	// awaited, formerMembers and formerKeys come from the saved
	// record (see restore_reasons.go, handover.go and rejoined).
	awaited       []string
	formerMembers []inventory.EntityID
	formerKeys    []detection.Key
	// formerAdvisories are the risks the record was saved with
	// (restore_advisory.go), kept for the next save until a member is
	// back.
	formerAdvisories []detection.Key
	// trafficLost records that a Service in the impact, routed to by an
	// Ingress or route, has no ready backends or mostly failing ones.
	// It is recomputed with the impact; the traffic-lost page reads it.
	trafficLost bool
	// servingDown records that a user-facing workload in the root or
	// impact has no ready replica. It is recomputed with the impact;
	// the last-replica-down page reads it.
	servingDown bool
	// youngNetwork records that the only critical members are pods'
	// network setup failures on nodes that just joined (see
	// young_node_page.go): no page rule pages it.
	youngNetwork bool
	// hostedFailing records that a pod running on the root node is not
	// ready. It is recomputed with the radius (unaffected).
	hostedFailing bool
	// admissionBlocked records that the root is a fail-closed admission
	// webhook whose failed calls block creates. Such a root often has
	// no finding of its own (its endpoints are ready, its backend just
	// does not answer), so its members alone are not critical. It is
	// recomputed with the impact; the admission-blocked page reads it.
	admissionBlocked bool
	// rejectionSeen records that a request was refused because of the
	// incident's webhooks (idleWebhook), and when it was last seen. The
	// time is persisted, so a restored page keeps what it earned.
	rejectionSeen bool
	rejectionAt   time.Time
	// routedMissing records that the root is a Service an Ingress or
	// route sends traffic to and that does not exist: every request
	// routed to it fails. A Gateway API route reports this through a
	// generic, non-critical condition, so its members alone are not
	// critical either. It is recomputed with the impact.
	routedMissing bool
	// RootMissing: a leftover group's root does not exist; not saved.
	RootMissing bool `json:"-"`
	// chronic is how long the failure had already lasted when the
	// incident opened, when every member that may interrupt anyone is
	// that old (see old_problem.go). Zero for a new onset.
	chronic time.Duration
}

// criticalRoot reports a root that takes something away from everyone
// by itself, whatever the severity of the findings it explains.
func (inc *Incident) criticalRoot() bool {
	return inc.admissionBlocked || inc.routedMissing
}

// TrafficLost reports an incident that takes requests away from
// someone: a Service in its impact, routed to by an Ingress or route,
// has no ready backends or mostly failing ones. Digest lists put such
// incidents first.
func (inc Incident) TrafficLost() bool {
	return inc.trafficLost
}

package incident

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// Compatibility contract: the fingerprint is persisted as Incident.Digest
// and compared after a restart. Changing the parts of an existing
// incident (their order, their text, or adding one that is always
// present) makes every restored incident look changed and sends an
// update about nothing. So a new part is appended only under a condition
// that is false for incidents that never had it, and adoptFingerprints
// covers the rest.

// fingerprint hashes what a reader would notice: tier, root, the cause's
// identity, the root's own conditions and the size of the impact. It is
// stored as Incident.Digest; an unchanged fingerprint is never re-sent.
// Symptoms of affected entities count only through the impact size,
// at its peak: only growth is news.
// Free text such as summaries carries live counters, percentages and
// estimates, so it never enters the fingerprint.
func fingerprint(p *Incident) string {
	names := make([]string, 0, len(p.Members)+len(p.rootReasons))
	for key, s := range p.Members {
		if key.Entity == p.Root && !s.Symptom && !s.Advisory &&
			!restatedOnce(p, key.Reason) {
			names = append(names, key.Reason)
		}
	}
	for reason, again := range p.rootReasons {
		if !again {
			names = append(names, reason)
		}
	}
	sort.Strings(names)
	parts := []string{
		strconv.Itoa(int(p.Tier)), p.Root.String(), p.causePart(),
		strings.Join(uniq(names), ","),
		impactBucket(max(p.impactPeak, impactSize(p))),
		strconv.Itoa(int(p.State)),
	}
	// What kwatch cannot see is not read: a gap that surfaces after the
	// announcement (a pod stuck on a node it may not list) is no news of
	// the failure itself, and the next update carries it anyway.
	if object := affectedObject(p); object != "" {
		// An object the cause reaches through a dependency (an Ingress
		// waiting for a Secret the root makes) is news once it joins:
		// the impact size does not count it.
		parts = append(parts, "affected:"+object)
	}
	if p.Root.Kind == kube.KindExternalEndpoint &&
		max(p.impactPeak, impactSize(p)) > 0 {
		// Which workloads call an endpoint outside the cluster is what
		// a reader cannot guess from "it is down": the first one that
		// fails on it is news. A node or a DNS outage says that much.
		parts = append(parts, "callers")
	}
	if rolloutStuck(p) {
		// The release failing is news once: the message changes its
		// title to the failed release, whichever pod it began with.
		parts = append(parts, "release-failed")
	}
	if p.stagePeak >= stageCrashLoop {
		// A member crash-looping is news once, whenever it begins.
		parts = append(parts, "crash-loop")
	}
	if p.Delivery.RolledUp() {
		// A roll-up named this incident once; more pods failing is
		// the news no other message would carry.
		parts = append(parts, "pods:"+podBucket(p.Delivery.PodPeak()))
	}
	if p.Attempt != nil {
		// Each fix attempt, and the word that it still fails, is news.
		parts = append(parts, "attempt:"+p.Attempt.Revision+"@"+
			p.Attempt.At.UTC().Format(time.RFC3339)+
			strconv.FormatBool(p.attemptLate))
	}
	if len(p.Alerts) > 0 {
		// The first alert attached is news; later ones are not.
		parts = append(parts, "alert")
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:hashBytes])
}

// restatedOnce is restated as it was decided when the reason was first
// remembered: what clears later (a condition the repeat confirmed) must
// not turn the repeat into news, nor an improvement into an update.
func restatedOnce(p *Incident, reason string) bool {
	if again, ok := p.rootReasons[reason]; ok {
		return again
	}
	return restated(p, reason)
}

// restated reports a reason that only repeats, at a later stage, what
// p already says. A workload whose Service has no endpoints is not
// serving, and people were told so; learning that its pods run but never
// become ready adds a stage to that story, not a new problem.
//
// A workload that is merely unavailable is different: "never became
// healthy" after minutes of waiting is a milestone of its own, so only
// the Service's word restates it.
func restated(p *Incident, reason string) bool {
	if strings.HasPrefix(reason, reasons.UnusualEventPrefix) {
		return eventRestated(p, reason)
	}
	if reason != reasons.WorkloadNeverReady || neverHealthy(p) {
		return false
	}
	for key, s := range p.Members {
		if !s.Advisory && notReadyTold[key.Reason] {
			return true
		}
	}
	return false
}

// neverHealthy reports a workload whose first rollout never became
// healthy: that it never worked since it was created is news of its own
// (compose/first_rollout.go), unlike a workload that stopped being ready.
func neverHealthy(p *Incident) bool {
	for key, s := range p.Members {
		if key.Reason != reasons.WorkloadNeverReady {
			continue
		}
		for _, e := range s.Evidence {
			if e.Label == detection.EvidenceNeverHealthy {
				return true
			}
		}
	}
	return false
}

// notReadyTold are findings that already say the workload's pods are not
// ready: learning later that they run but never got ready says nothing
// new (WorkloadNeverReady).
var notReadyTold = map[string]bool{
	reasons.ServiceNoEndpoints:   true,
	reasons.ReadinessProbeFailed: true,
	reasons.ContainersNotReady:   true,
}

// eventRestated reports a repeated Warning event on the root
// (UnusualEvent.*) while the root has a failing finding of its own, such
// as a condition that is not ready: the repeat only confirms what the
// incident already says. It never counts by itself, so the event's
// window opening or closing sends nothing either.
func eventRestated(p *Incident, reason string) bool {
	for key, s := range p.Members {
		if key.Entity == p.Root && key.Reason != reason && !s.Advisory &&
			!s.Symptom &&
			!strings.HasPrefix(key.Reason, reasons.UnusualEventPrefix) {
			return true
		}
	}
	return false
}

// causeIdentity names the cause (causeOwnIdentity) and, while it only
// ties with the root a listing told (tiedWithTold), that tie. The tie
// is appended only then, so other fingerprints stay as persisted.
func causeIdentity(p *Incident) string {
	id := causeOwnIdentity(p)
	if tiedWithTold(p) {
		id += ";tied:" + p.Cause.Rival.Root.String()
	}
	return id
}

// causeOwnIdentity names the cause by rule, blamed entity, the reasons of
// the root's own findings and the blamed change.
//
// A cause that blames the incident's own root and no change tells the
// reader nothing the fingerprint does not already hold, except root
// findings that are not members: the root and its member reasons count on
// their own. Only those extra findings name it, so a cause appearing for
// an incident that already stated its root is not news.
func causeOwnIdentity(p *Incident) string {
	c := p.Cause
	if c == nil {
		return ""
	}
	change := changeIdentity(c.Change)
	if p.causeChain {
		// The cause flips between a pod, a Service and the workload, or
		// between runs, for the same failures. Only a reason never seen
		// before in this incident is news, whichever object carries it.
		return "chain:" + strings.Join(
			notOfRoot(p, seenReasons(p.seenCauseFindings(c))), ",")
	}
	if c.Root == p.Root && change == "" {
		return strings.Join(p.extraRootFindings(c), ",")
	}
	return strings.Join([]string{
		c.Rule, c.Root.String(),
		strings.Join(p.seenCauseFindings(c), ","), change,
	}, ";")
}

// extraRootFindings lists the cause's root findings that are not
// members of p, as rootFindingReasons does, and were not members of the
// restored record either: a finding the incident was saved with joins
// again when its detector raises it after the restart, which may be
// minutes later, and that is no news of the cause. The root's own
// findings a message told as members (ownTold) count the same way.
func (p *Incident) extraRootFindings(c *rootcause.CauseRecord) []string {
	out := rootFindingReasons(c, p.Members)
	saved := map[string]bool{}
	for _, key := range p.formerKeys {
		saved[key.Entity.String()+"="+key.Reason] = true
	}
	// The root's own finding that was a member and left (its probe
	// cleared while neighbours keep the incident open) is the same
	// finding: it only stopped being a member.
	for pair := range p.causes.ownTold {
		saved[pair] = true
	}
	if len(saved) == 0 {
		return out
	}
	return slices.DeleteFunc(out, func(pair string) bool {
		return saved[pair]
	})
}

// noteOwnTold remembers the root's own findings that are members now, as
// the message p sends tells them. One that later leaves the members while
// the cause still names it (its probe cleared, neighbours keep the
// incident open) is the same finding, told: not a new one of the cause.
func (p *Incident) noteOwnTold() {
	for key, s := range p.Members {
		if key.Entity != p.Root || s.Symptom || s.Advisory {
			continue
		}
		if p.causes.ownTold == nil {
			p.causes.ownTold = map[string]struct{}{}
		}
		p.causes.ownTold[key.Entity.String()+"="+key.Reason] = struct{}{}
	}
}

// changeIdentity names a blamed change. One revision is one release: the
// API server stamps its creation and the spec write that follows seconds
// apart, and the reasoning moves the blame between those records. Only a
// change without a revision is told apart by its time.
func changeIdentity(change *inventory.Change) string {
	if change == nil {
		return ""
	}
	out := change.Entity.String() + "@" + change.Revision
	if change.Revision == "" {
		out += "@" + change.At.UTC().Format(time.RFC3339)
	}
	return out
}

// seenCauseFindings lists the cause's root findings and those it had
// earlier in this incident. A finding that ages out, such as a window of
// events, leaves the cause only because time passed; it is not news.
func (p *Incident) seenCauseFindings(c *rootcause.CauseRecord) []string {
	out := rootFindingReasons(c, nil)
	for pair := range p.causeFindings {
		out = append(out, pair)
	}
	sort.Strings(out)
	return uniq(out)
}

// seenReasons keeps the reason of each "entity=reason" pair, sorted and
// without repeats.
func seenReasons(pairs []string) []string {
	out := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		out = append(out, pair[strings.LastIndexByte(pair, '=')+1:])
	}
	sort.Strings(out)
	return uniq(out)
}

// notOfRoot drops the reasons the root's own conditions already put in
// the fingerprint: the blame reaching them adds nothing.
func notOfRoot(p *Incident, names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		if _, own := p.rootReasons[name]; !own {
			out = append(out, name)
		}
	}
	return out
}

// rootFindingReasons lists the cause's root findings as sorted, unique
// "entity=reason" pairs, leaving out those that are members.
func rootFindingReasons(
	c *rootcause.CauseRecord, members map[detection.Key]detection.Finding,
) []string {
	reasons := make([]string, 0, len(c.RootFindings))
	for _, s := range c.RootFindings {
		if _, member := members[s.Key()]; member {
			continue
		}
		reasons = append(reasons, s.Entity.String()+"="+s.Reason)
	}
	sort.Strings(reasons)
	return uniq(reasons)
}

// maxCauseFindings bounds the root findings an open incident remembers.
// A chronic incident whose cause is a crash loop of replaced pods would
// otherwise add one entry for every pod it ever had.
const maxCauseFindings = 256

// rememberCauseFinding adds one "entity=reason" pair, unless the set is
// full and the pair is new.
func (p *Incident) rememberCauseFinding(pair string) {
	if p.causeFindings == nil {
		p.causeFindings = map[string]struct{}{}
	}
	if _, known := p.causeFindings[pair]; !known &&
		len(p.causeFindings) >= maxCauseFindings {
		return
	}
	p.causeFindings[pair] = struct{}{}
}

// rememberRootReasons adds the root's current own reasons to the set the
// fingerprint reads. A reason that clears while the incident stays open
// is not news; the incident's recovery is.
func (p *Incident) rememberRootReasons() {
	if p.Cause != nil {
		for _, pair := range rootFindingReasons(p.Cause, nil) {
			p.rememberCauseFinding(pair)
		}
	}
	for key, s := range p.Members {
		if key.Entity != p.Root || s.Symptom || s.Advisory {
			continue
		}
		if p.rootReasons == nil {
			p.rootReasons = map[string]bool{}
		}
		if _, seen := p.rootReasons[key.Reason]; !seen {
			p.rootReasons[key.Reason] = restated(p, key.Reason)
		}
	}
}

// restatedReasonList returns the remembered root reasons that only
// restated the incident, sorted, for the persisted record.
func (p *Incident) restatedReasonList() []string {
	var out []string
	for reason, again := range p.rootReasons {
		if again {
			out = append(out, reason)
		}
	}
	sort.Strings(out)
	return out
}

// rootReasonList returns the remembered root reasons, sorted, for the
// persisted record.
func (p *Incident) rootReasonList() []string {
	out := make([]string, 0, len(p.rootReasons))
	for reason := range p.rootReasons {
		out = append(out, reason)
	}
	sort.Strings(out)
	return out
}

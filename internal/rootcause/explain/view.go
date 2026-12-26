package explain

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// view is a Snapshot with the lookups one solve repeats, memoised.
// It lives for one call of Explain.
type view struct {
	s       Snapshot
	since   time.Time
	hops    map[inventory.EntityID][]hop
	selects map[inventory.EntityID]map[inventory.EntityID]bool
	texts   map[inventory.EntityID]string
	changes map[inventory.EntityID][]inventory.Change
	// explainedBy marks the failures some candidate other than their
	// own workload explains. It is filled once candidates are known.
	explainedBy map[inventory.EntityID]bool
	// explainedOutside marks those of them a candidate outside their
	// own workload explains.
	explainedOutside map[inventory.EntityID]bool
	// rejected collects why entities were dropped.
	rejected map[inventory.EntityID]rejectNote
	// checked lists, per failure, the upstream entities that showed
	// nothing wrong; see Trace.Checked.
	checked map[inventory.EntityID][]inventory.EntityID
	// inputs lists, per failure, the entities its walk went through.
	// A change to any of them can change the failure's explanation.
	inputs map[inventory.EntityID][]inventory.EntityID
	// gates lists, per entity, the entities whose findings decide
	// which hops lead out of it. They are inputs of every walk through
	// the entity: when one starts failing, the walk can reach further.
	gates map[inventory.EntityID][]inventory.EntityID
	// dnsSeen memoises dnsSignalled; nil until it is computed.
	// removedImages memoises removedImage by image.
	removedImages map[string]int
	// imageErrors memoises imageErrorAt per registry host.
	imageErrors map[string]bool
	// served memoises hostServed per registry host.
	served map[string]bool
	// silentImages memoises silentImagesAt per registry host.
	silentImages map[string]int
	dnsSeen      *bool
	// rbac memoises changedRBAC; nil until it is computed.
	rbac *[]inventory.EntityID
	// controllers memoises controllersOf per API group of a tool.
	controllers map[string][]inventory.EntityID
	// removed memoises removedOf per kind; nil until it is computed.
	removed map[inventory.Kind][]inventory.EntityID
	// writers memoises groupWriters; nil until it is computed.
	writers map[string][]inventory.EntityID
	// logins memoises loggedIn per registry host; nil until computed.
	logins map[string][]inventory.EntityID
	// unverified names, per failure, the kinds kwatch could not see
	// where a cause might have been.
	unverified map[inventory.EntityID][]string
	// blind holds the candidates capped for an unreadable kind a row
	// depends on, by candidate.
	blind map[inventory.EntityID]blindNote
	// calls and signatures memoise callOf and signatureOf per pod; an
	// empty value means the pod names none.
	calls      map[inventory.EntityID]endpointCall
	signatures map[inventory.EntityID]string
	// empty memoises emptyServices.
	empty []inventory.EntityID
	// refusing memoises refusingStores.
	refusing map[refusalKey][]inventory.EntityID
	// errorNodes memoises, per signature, the healthy nodes a failing
	// pod with it runs on (errorSharedOffNode); nil until computed.
	errorNodes map[string]map[inventory.EntityID]bool
	// podTally memoises the failing and all pods on nodes; nil until
	// failingElsewhere counts them.
	podTally *[2]int
	// slots memoises podSlotCount; nil until it is computed.
	slots *podSlotTally
	// compared lists, per failure, what the counterfactual checks
	// compared it with; see Trace.Compared.
	compared map[inventory.EntityID][]Comparison
	// stuckIndex memoises stuck(); nil until it is computed.
	stuckIndex *stuckGroups
	// callMemo holds what is read from error text and policies.
	callMemo
	// depUsers memoises dependencyDependents; nil until computed.
	depUsers map[string]map[inventory.EntityID]bool
	// kindEndpoints memoises endpointsOfKind; nil until computed.
	kindEndpoints map[string]map[string]timeValue
	// outside memoises outsideCalls; nil until computed.
	outside []outsideCall
	// blast holds, per changed candidate, the failing pods downstream
	// of it; filled by rank (see scoreBlastOverlap).
	blast map[inventory.EntityID]map[inventory.EntityID]bool
	// failing memoises failingPodSet; nil until computed.
	failingPods map[inventory.EntityID]bool
	// onsets memoises groupOnset per failure unit, and anchorOnsets when
	// each mode began at each anchor; both nil until computed.
	onsets       map[inventory.EntityID]timeValue
	anchorOnsets map[inventory.EntityID]map[detection.Mode]time.Time
	// agents memoises servingAgents per node.
	agents map[inventory.EntityID][]nodeAgent
	// history memoises historyFrom; zero until computed.
	history time.Time
	// exposures memoises exposureFrom per ConfigMap or Secret.
	exposures map[inventory.EntityID]timeValue
	// grouped memoises groupedNames; nil until it is computed.
	grouped map[kindPlace]map[string]bool
	// reachFrom holds, per entity a walk reached, where the causal
	// window of the earliest failure that reached it begins.
	reachFrom map[inventory.EntityID]time.Time
	// revisit is the earliest deadline noted by decidesAt.
	revisit time.Time
}

func newView(s Snapshot) *view {
	return &view{
		s: s, since: s.Now.Add(-s.window()),
		hops:       map[inventory.EntityID][]hop{},
		selects:    map[inventory.EntityID]map[inventory.EntityID]bool{},
		texts:      map[inventory.EntityID]string{},
		changes:    map[inventory.EntityID][]inventory.Change{},
		inputs:     map[inventory.EntityID][]inventory.EntityID{},
		gates:      map[inventory.EntityID][]inventory.EntityID{},
		unverified: map[inventory.EntityID][]string{},
		blind:      map[inventory.EntityID]blindNote{},
		calls:      map[inventory.EntityID]endpointCall{},
		signatures: map[inventory.EntityID]string{},
		reachFrom:  map[inventory.EntityID]time.Time{},
		exposures:  map[inventory.EntityID]timeValue{},
	}
}

// noteInputs records what the walk from a failure went through,
// including the gates of every entity it expanded.
func (v *view) noteInputs(effect inventory.EntityID, reached []reach) {
	ids := []inventory.EntityID{effect}
	if pod, ok := v.podOf(effect); ok && pod != effect {
		ids = append(ids, pod)
	}
	for _, r := range reached {
		ids = append(ids, r.id)
	}
	walked := ids
	for _, id := range walked {
		ids = append(ids, v.gates[id]...)
	}
	v.inputs[effect] = ids
}

// gate records that whether a hop leads out of from depends on the
// findings of to.
func (v *view) gate(from, to inventory.EntityID) {
	for _, known := range v.gates[from] {
		if known == to {
			return
		}
	}
	v.gates[from] = append(v.gates[from], to)
}

// failing reports whether id has a Failing or Degraded finding.
func (v *view) failing(id inventory.EntityID) bool {
	for _, f := range v.s.Findings[id] {
		if unhealthy(f) {
			return true
		}
	}
	return false
}

// unitFailing reports whether a pod or any of its containers fails.
func (v *view) unitFailing(id inventory.EntityID) bool {
	if v.failing(id) {
		return true
	}
	if id.Kind != kube.KindPod {
		return false
	}
	for _, container := range v.s.Model.Related(
		id, inventory.PartOf, inventory.Incoming,
	) {
		if v.failing(container) {
			return true
		}
	}
	return false
}

// unitGate is unitFailing for a hop out of a pod: the pod's containers
// gate the hop.
func (v *view) unitGate(pod inventory.EntityID) bool {
	for _, container := range v.s.Model.Related(
		pod, inventory.PartOf, inventory.Incoming,
	) {
		v.gate(pod, container)
	}
	return v.unitFailing(pod)
}

// changesOf returns id's changes inside the causal window of the
// failures that reached it (see change_window.go), which a failing
// run's exposure can extend (see changeFrom). The window can still
// grow while the walks run, so what is cached is every change the
// history keeps and the window is applied on each call.
func (v *view) changesOf(id inventory.EntityID) []inventory.Change {
	if v.s.Changes == nil {
		return nil
	}
	kept := v.historyOf(id)
	from := v.changeFrom(id)
	var out []inventory.Change
	for _, change := range kept {
		if !change.At.Before(from) && !v.s.createdToFail(id, change) &&
			!v.labelEdit(change) {
			out = append(out, change)
		}
	}
	return out
}

// dropHarmlessCreations removes the creation of a ConfigMap, Secret or
// ServiceAccount. Creating one can only satisfy a reference, never break
// it, and a new namespace creates kube-root-ca.crt and the default
// ServiceAccount that every pod in it references: counting them would
// blame a healthy bootstrap object for the pod's own failure. The
// creation of an object deleted since is dropped too: what is missing now
// is explained by the deletion.
func dropHarmlessCreations(changes []inventory.Change) []inventory.Change {
	out := changes[:0:0]
	for _, change := range changes {
		if change.Created && (kube.HarmlessToCreate(change.Entity.Kind) ||
			deletedSince(changes, change)) {
			continue
		}
		out = append(out, change)
	}
	return out
}

// text is an effect's error text: its findings and the recent notes of
// the entity and its pod. Signals and specificity read it.
func (v *view) text(id inventory.EntityID) string {
	if cached, ok := v.texts[id]; ok {
		return cached
	}
	var parts []string
	for _, f := range v.s.Findings[id] {
		parts = append(parts, f.Summary)
		for _, e := range f.Evidence {
			parts = append(parts, e.Value)
		}
	}
	sources := []inventory.EntityID{id}
	if pod, ok := v.podOf(id); ok && pod != id {
		sources = append(sources, pod)
	}
	for _, source := range sources {
		for _, note := range v.s.Model.Notes(source, v.since) {
			parts = append(parts, note.Message)
		}
	}
	out := strings.Join(parts, " ")
	v.texts[id] = out
	return out
}

// errorText is the error text of an effect without kwatch's own finding
// summaries: the evidence Kubernetes or the workload reported, and the
// recent notes. A summary that names a Service ("backend istiod has no
// ready pods") is kwatch naming it, which proves nothing.
func (v *view) errorText(id inventory.EntityID) string {
	return v.errorParts(id, true)
}

// outsideText is errorText without the program's own last words (the
// "error" evidence): what the cluster reports about the effect. A
// program names itself in its own output ("orders: db down"), so those
// words cannot show that its own workload is the cause.
func (v *view) outsideText(id inventory.EntityID) string {
	return v.errorParts(id, false)
}

func (v *view) errorParts(id inventory.EntityID, output bool) string {
	var parts []string
	for _, f := range v.s.Findings[id] {
		for _, e := range f.Evidence {
			if output || e.Label != detection.EvidenceError {
				parts = append(parts, e.Value)
			}
		}
	}
	if line := v.previousLogLine(id); output && line != "" {
		parts = append(parts, line)
	}
	sources := []inventory.EntityID{id}
	if pod, ok := v.podOf(id); ok && pod != id {
		sources = append(sources, pod)
	}
	for _, source := range sources {
		for _, note := range v.s.Model.Notes(source, v.since) {
			parts = append(parts, note.Message)
		}
	}
	return strings.Join(parts, " ")
}

// unitErrorText is errorText for a pod together with its containers,
// which carry the crash that the pod itself only summarises.
func (v *view) unitErrorText(pod inventory.EntityID) string {
	parts := []string{v.errorText(pod)}
	for _, container := range v.s.Model.Related(
		pod, inventory.PartOf, inventory.Incoming,
	) {
		parts = append(parts, v.errorText(container))
	}
	return strings.Join(parts, " ")
}

// effectState is how a failing entity is matched as a row's effect.
func (v *view) effectState(id inventory.EntityID) state {
	modes := append(findingModes(v.s.Findings[id]), v.evictedPodModes(id)...)
	verdicts := append(v.containerVerdicts(id), v.evictedVerdicts(id)...)
	return state{id: id, modes: modes,
		text: v.text(id), errText: v.errorText(id),
		verdicts: verdicts, ran: v.hasRun(id),
		agent: v.daemonPod(id), newRevision: v.onNewRevision(id)}
}

// causeState is how an upstream entity is matched as a row's cause:
// its findings plus the pseudo modes of changes, absence and virtual
// kinds. The effect matters for virtual kinds, whose state is read from
// the effect's error text.
func (v *view) causeState(
	id, effect inventory.EntityID, link LinkType,
) state {
	if link == LinkAdmits && v.admitsElsewhere(id, effect) {
		return state{id: id}
	}
	modes := findingModes(v.s.Findings[id])
	if link == LinkOwns && v.refusedByWebhookCall(id) {
		// Its creates are refused before they are judged: its failure
		// is the webhook's, and it explains nothing it owns.
		modes = nil
	}
	if link == LinkProduces && v.makerLacks(id) {
		// It waits for a tool object nobody made, which explains it and
		// what waits for it.
		modes = nil
	}
	if link == LinkNodeAgent && len(modes) == 0 && v.agentUnready(id) {
		modes = pseudoFailing(detection.ModeNotReady)
	}
	modes = append(modes, v.changeModes(id, effect, link)...)
	if link == LinkSelf {
		// A workload's own faults are read from the failing container.
		modes = append(modes, v.selfConfigModes(effect)...)
	} else {
		modes = append(modes, v.virtualModes(id, effect, link)...)
		modes = append(modes, v.declaredModes(id, effect, link)...)
		modes = append(modes, v.injectorModes(link)...)
		modes = v.withoutRepeatedEmptiness(id, effect, link, modes)
	}
	if link == LinkUses {
		modes = v.usesModes(id, effect, modes)
	}
	return state{id: id, modes: modes}
}

// usesModes trims and extends the modes of a cause that the effect
// uses (a Secret, or the tool object that makes it).
func (v *view) usesModes(
	id, effect inventory.EntityID, modes []modeHealth,
) []modeHealth {
	if !v.isPullLogin(id, effect) && v.optionalFor(id, effect) {
		modes = slices.DeleteFunc(modes, func(m modeHealth) bool {
			return m.pseudo && m.mode == ModeMissing
		})
	}
	secret := id.Kind == kube.KindSecret
	if secret && (v.pullFailing(effect) || v.pullOnly(id, effect)) &&
		!v.isPullLogin(id, effect) {
		// A failed pull blames a Secret only as the pod's login, and
		// a Secret that is only a login is blamed for nothing else.
		modes = withoutPseudo(modes)
	}
	if v.producerFailing(id) || v.producerLacks(id) {
		// The tool object that should make the Secret fails: it is
		// the cause (producer-failing), not the Secret's absence.
		modes = withoutPseudo(modes)
	}
	if secret && v.pullFailing(effect) && v.wrongTypePullLogin(id, effect) {
		modes = append(modes, pseudoFailing(ModeWrongType)...)
	}
	return modes
}

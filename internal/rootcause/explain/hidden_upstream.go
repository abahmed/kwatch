package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// hiddenUpstreamOf names, in plain words, the unreadable kinds that the
// row blaming cause for effect depends on.
func (v *view) hiddenUpstreamOf(
	row string, cause, effect inventory.EntityID, proved bool,
) []string {
	var out []string
	for _, entry := range hiddenUpstream {
		if entry.unproved && proved ||
			!entry.applies(v, row, cause, effect) {
			continue
		}
		if entry.policyDoubt {
			out = append(out, v.policyDoubt(effect)...)
			continue
		}
		for _, kind := range entry.kinds {
			if !v.s.verifiable(kind) {
				out = append(out, rootcause.UnverifiedScope(
					inventory.EntityID{Kind: kind}))
			}
		}
	}
	return rootcause.MergeUnverified(out)
}

// applies reports an entry for the row that blames cause for effect:
// the blamed object, the failure's error and the entry's conditions
// all accept it.
func (e upstreamRow) applies(
	v *view, row string, cause, effect inventory.EntityID,
) bool {
	return e.row == row &&
		(e.cause == "" || e.cause == cause.Kind) &&
		(e.when == nil || e.when(cause)) &&
		(e.whenCause == nil || e.whenCause(v, cause)) &&
		(e.whenFailure == nil || e.whenFailure(v, effect)) &&
		(e.whenBoth == nil || e.whenBoth(v, cause, effect)) &&
		hasSignal(e.signal, v.errorText(effect))
}

// blindToHiddenUpstream reports a candidate whose every failure it
// covers through a row that depends on a kind kwatch cannot read: the
// state it blames may be that kind's doing, so nothing is stated, and
// the message says the cause is unknown and names what is unreadable.
// It records that on the failures the candidate covers, with the score
// it had. A candidate
// that covers any failure through another row has its own proof; its
// own failure, which no row explains, does not count.
func (v *view) blindToHiddenUpstream(
	c *candidate, got []Contribution, score float64,
) bool {
	var notes []string
	proved := provedByRelease(got)
	for _, effect := range c.direct() {
		how := c.covers[effect]
		if how.derived || how.match.row.Name == selfRow.Name ||
			effect == c.id && len(c.others()) > 0 ||
			ownServiceDown(how.match.row.Name, effect) ||
			v.callsBrokenBy(c, how.match.row.Name) {
			continue
		}
		hidden := v.hiddenUpstreamOf(how.match.row.Name, c.id, effect,
			proved)
		if len(hidden) == 0 {
			return false
		}
		notes = append(notes, hidden...)
	}
	if len(notes) == 0 {
		return false
	}
	v.blind[c.id] = blindNote{raw: score, effects: c.direct(),
		notes: rootcause.MergeUnverified(notes)}
	for _, effect := range c.direct() {
		v.unverified[effect] = rootcause.MergeUnverified(
			v.unverified[effect], notes)
	}
	return true
}

// provedByRelease reports a score that rests on what a release changed:
// only its new revision fails, or a value it set fits the errors.
func provedByRelease(got []Contribution) bool {
	for _, g := range got {
		if g.Weight > 0 && (discriminating[g.Code] ||
			g.Code == rootcause.ProofNewRevisionFails) {
			return true
		}
	}
	return false
}

// failsOnClusterCall reports a failure whose error is a failed call to a
// host that only the cluster knows, named with its port or in full.
func (v *view) failsOnClusterCall(effect inventory.EntityID) bool {
	text := v.errorText(effect)
	if unit, ok := v.unitOf(effect); ok {
		text = v.unitErrorText(unit)
	}
	text = strings.ToLower(text)
	if endpointClass(text) == "" && !callFailed.MatchString(text) {
		return false
	}
	for _, mention := range serviceMentions {
		for _, m := range mention.FindAllStringSubmatch(text, -1) {
			ported := len(m) > 2 && m[2] != "" && m[2] != "53"
			if !localHosts[m[1]] && (ported || clusterLocal(m[1])) &&
				clusterEndpoint(inventory.EntityID{
					Kind: KindExternalEndpoint, Name: m[1]}) {
				return true
			}
		}
	}
	return false
}

package incident

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// Fix says how an earlier occurrence of an incident ended. Values are
// stable: they are persisted.
type Fix string

// Fixes, derived from the change outcomes seen while the incident was
// open.
const (
	FixRollback     Fix = "rollback"
	FixConfig       Fix = "config fix"
	FixNodeReplaced Fix = "node replaced"
	FixChange       Fix = "change"
	FixNone         Fix = "recovered without change"
)

// maxHistory bounds the earlier occurrences kept per incident.
const maxHistory = 30

// HistoryKept is how many earlier occurrences an incident keeps, so a
// reader of History can tell a full list from a complete one.
const HistoryKept = maxHistory

// Occurrence is one earlier, resolved occurrence of the same root.
type Occurrence struct {
	Mode detection.Mode `json:",omitempty"`
	// Modes are all the modes the occurrence's members had, Mode
	// included; older records have none.
	Modes    []detection.Mode `json:",omitempty"`
	Opened   time.Time
	Resolved time.Time
	Fix      Fix
	// Heard is true when the occurrence was announced. A blip that
	// recovered inside its settle, or a root another incident took over
	// first, is remembered for routines and flapping but is not "the
	// second time this week" to anyone.
	Heard bool `json:",omitempty"`
	// Trigger is what the occurrence's cause was blamed on, as one of
	// the TriggerOf words, or empty when none was named.
	Trigger string `json:",omitempty"`
	// Page is true when the occurrence paged, or would have if a repeat
	// had not been held. A page that re-opens soon after one is a
	// repeat of the same outage.
	Page bool `json:",omitempty"`
	// Digested is when a digest last listed the occurrence.
	Digested time.Time `json:",omitempty"`
	// Fingerprint, FixWhat and FixBy came with the 30-day recurrence
	// line; older records lack them and count without a fix. FixWhat is
	// set only when kwatch saw a change close the occurrence, FixBy is
	// that change's actor when known. Resolved is when it was fixed.
	Fingerprint string `json:",omitempty"`
	FixWhat     string `json:",omitempty"`
	FixBy       string `json:",omitempty"`
	// Cure is the Recovery's; older records have none.
	Cure *Cure `json:",omitempty"`
	// Errors are hashes of the errors it left (past_error.go), Ended the
	// change it recovered after (fix_undone.go); older records have none.
	Errors []string `json:",omitempty"`
	Ended  *EndedBy `json:",omitempty"`
	// Split is true when it ended because its failures left for causes
	// of their own (apart.go): nothing recovered then.
	Split bool `json:",omitempty"`
}

// Triggers are the kinds of cause a recurrence can share.
const (
	TriggerRollout = "rollout"
	TriggerConfig  = "config change"
	TriggerNode    = "node"
)

// TriggerOf classifies a cause as one of the triggers, or "".
func TriggerOf(cause *rootcause.CauseRecord) string {
	if cause == nil {
		return ""
	}
	switch cause.Rule {
	case explain.RuleRollout, explain.RuleOwnChange:
		return TriggerRollout
	case explain.RuleConfigMissingOrChanged, explain.RuleConfigMapMissingOrChanged:
		if cause.Change != nil {
			return TriggerConfig
		}
	}
	if cause.Root.Kind == kube.KindNode {
		return TriggerNode
	}
	return ""
}

// Duration is how long the occurrence lasted.
func (o Occurrence) Duration() time.Duration {
	return o.Resolved.Sub(o.Opened)
}

// Describe renders "same as Tue 14:02 UTC, fixed by rollback" or "same as
// Tue 14:02 UTC, recovered without change".
func (o Occurrence) Describe() string {
	when := "same as " + o.Opened.UTC().Format("Mon 15:04") + " UTC"
	switch o.Fix {
	case "":
		return when
	case FixNone:
		return when + ", " + string(FixNone)
	}
	return when + ", fixed by " + string(o.Fix)
}

// LastOccurrence returns the most recent earlier occurrence with the
// incident's mode, for messages such as "same as Tue 14:02, fixed by
// rollback". An incident without a mode matches any occurrence.
func (inc *Incident) LastOccurrence() (Occurrence, bool) {
	for i := len(inc.History) - 1; i >= 0; i-- {
		o := inc.History[i]
		if inc.Mode == "" || o.Mode == "" || o.Mode == inc.Mode {
			return o, true
		}
	}
	return Occurrence{}, false
}

// occurrenceOf closes p as one occurrence.
func occurrenceOf(p *Incident) Occurrence {
	what, by := fixedWhat(p)
	trigger := TriggerOf(p.Cause)
	return Occurrence{
		Fingerprint: FingerprintOf(p.Root, trigger, p.Mode),
		FixWhat:     what, FixBy: by, Cure: p.Recovery.Cure,
		Mode: p.Mode, Modes: p.modeList(), Opened: p.Opened,
		Resolved: p.Resolved, Fix: p.Fix,
		Heard: p.sent.told, Trigger: TriggerOf(p.Cause),
		Page:     pagedOccurrence(p),
		Digested: p.DigestedAt,
		Errors:   p.marks.Errors, Ended: endedBy(p),
		Split: p.EndedApart(),
	}
}

// pagedOccurrence reports a page that people (or the pagers) got: an
// announcement that was decided but dropped or held and never sent paged
// nobody, so it must not suppress the next real page as a "repeat".
func pagedOccurrence(p *Incident) bool {
	return !p.Announced.IsZero() && isPage(p) &&
		(p.sent.told || p.Delivery.OpenAtPagers())
}

// appendHistory returns history with o appended, keeping the most recent
// maxHistory entries.
func appendHistory(history []Occurrence, o Occurrence) []Occurrence {
	out := append(append([]Occurrence(nil), history...), o)
	if over := len(out) - maxHistory; over > 0 {
		out = append(out[:0:0], out[over:]...)
	}
	return out
}

// incidentMode picks the mode of the root's own finding, or of the first
// member by key when the root has none. Configuration risks never name
// the mode: they come and go on their own, so a mode taken from one would
// differ between occurrences of the same failure and the problem would
// never be recognised as known. They are used only when nothing else is.
func incidentMode(p *Incident) detection.Mode {
	keys := make([]detection.Key, 0, len(p.Members))
	for key, member := range p.Members {
		if !isRisk(member) {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		for key := range p.Members {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Entity != keys[j].Entity {
			return keys[i].Entity.String() < keys[j].Entity.String()
		}
		return keys[i].Reason < keys[j].Reason
	})
	for _, key := range keys {
		if key.Entity == p.Root {
			return p.Members[key].Mode
		}
	}
	if len(keys) > 0 {
		return p.Members[keys[0]].Mode
	}
	return p.Mode
}

// isRisk reports a configuration risk finding.
func isRisk(f detection.Finding) bool {
	return f.Advisory || strings.HasPrefix(f.Reason, reasons.RiskPrefix)
}

// fixOf judges how p ended at now from the change history around its
// root. Without a model the fix is unknown and left empty.
func fixOf(model inventory.HistoryReader, p *Incident, now time.Time) Fix {
	if model == nil {
		return ""
	}
	outcomes := model.ChangeOutcomes(
		p.Root, p.Opened.Add(-inventory.MaxEffectWindow), now)
	for _, outcome := range outcomes {
		if outcome.Outcome == inventory.OutcomeReverted &&
			!outcome.Reverted.Before(p.Opened) {
			return FixRollback
		}
	}
	if nodeReplaced(model, p) {
		return FixNodeReplaced
	}
	return fixByChanges(outcomes, notAFixOf(model, p.Root), p.Opened, now)
}

// fixingChange is the latest change around p's root made while it was
// open that can be a fix (see notAFix): the change that most likely
// fixed it, so the resolve can say who fixed it and how. Nil when
// nothing changed or without a model.
func fixingChange(
	model inventory.HistoryReader, p *Incident, now time.Time,
) *inventory.Change {
	if model == nil {
		return nil
	}
	var latest *inventory.Change
	skip := notAFixOf(model, p.Root)
	for _, outcome := range model.ChangeOutcomes(
		p.Root, p.Opened.Add(-inventory.MaxEffectWindow), now,
	) {
		for _, change := range outcome.Set.Changes {
			if change.At.Before(p.Opened) || change.At.After(now) ||
				skip(change) {
				continue
			}
			if latest == nil || change.At.After(latest.At) {
				found := change
				latest = &found
			}
		}
	}
	return latest
}

// scaleOnly reports a change of replica counts or autoscaler bounds
// only. An autoscaler reacts to an incident; it is not its fix.
func scaleOnly(change inventory.Change) bool {
	return change.Classify() == inventory.ClassScale
}

// notAFix reports a change that is never credited with ending an
// incident. A scale is a reaction to it. A node's taints follow its
// conditions: Kubernetes removes them itself when the node is ready
// again (SystemChange). A pod that is created or deleted is the
// failure going on or the pod being replaced, such as a crashing pod
// someone deleted to restart it: the new pod runs, but nothing changed.
// The mark a deletion leaves on a pod before it goes is the same. A node
// that joins is a machine starting, not someone fixing anything.
func notAFix(change inventory.Change) bool {
	return scaleOnly(change) || SystemChange(change) ||
		(change.Entity.Kind == kube.KindPod &&
			(change.Created || change.Deleted || deletionMark(change))) ||
		(change.Entity.Kind == kube.KindNode && change.Created)
}

// deletionMark reports an edit that only marks a pod for deletion.
func deletionMark(change inventory.Change) bool {
	return len(change.Fields) == 1 &&
		change.Fields[0].Path == "metadata.deletionTimestamp"
}

// fixByChanges names the fix from changes made after the incident
// opened, skipping those skip says are no fix.
func fixByChanges(
	outcomes []inventory.ChangeOutcome,
	skip func(inventory.Change) bool, opened, until time.Time,
) Fix {
	fix := FixNone
	for _, outcome := range outcomes {
		for _, change := range outcome.Set.Changes {
			if change.At.Before(opened) || change.At.After(until) ||
				skip(change) {
				continue
			}
			if change.Classify() == inventory.ClassConfig {
				return FixConfig
			}
			fix = FixChange
		}
	}
	return fix
}

// nodeReplaced reports a node root that failed for real and is gone, or
// was followed by a node added while the incident was open. A drain is
// maintenance, and a node that joined somewhere else says nothing about
// this one, so neither counts.
func nodeReplaced(model inventory.HistoryReader, p *Incident) bool {
	if p.Root.Kind != kube.KindNode || !hadNodeFailure(p) {
		return false
	}
	node, ok := model.Entity(p.Root)
	if !ok {
		return true
	}
	// A node still ready and in use was not replaced by a neighbour
	// that joined beside it, as a scale-up adds while one node is out
	// of pod addresses.
	if !nodeLeaving(node) {
		return false
	}
	for _, set := range model.RecentChangeSets(p.Opened) {
		for _, change := range set.Changes {
			if change.Classify() == inventory.ClassNodeAdded &&
				!change.At.Before(p.Opened) &&
				sameNodeGroup(model, p.Root, change.Entity) {
				return true
			}
		}
	}
	return false
}

// hadNodeFailure reports that the node had a failing finding of its own
// other than being drained: members now, or reasons seen before they
// cleared.
func hadNodeFailure(p *Incident) bool {
	for key, s := range p.Members {
		if key.Entity == p.Root && !s.Advisory &&
			key.Reason != reasons.NodeDraining {
			return true
		}
	}
	for reason := range p.rootReasons {
		if reason != reasons.NodeDraining {
			return true
		}
	}
	return false
}

// sameNodeGroup reports whether an added node could replace the root:
// it shares the root's node pool or zone. When the root has neither (or
// is gone and cannot be asked), nothing says otherwise, so it matches.
func sameNodeGroup(
	model inventory.HistoryReader, root, added inventory.EntityID,
) bool {
	known := false
	for _, group := range []inventory.Kind{kube.KindNodePool, kube.KindZone} {
		want := relatedOfKind(model, root, group)
		if len(want) == 0 {
			continue
		}
		known = true
		for _, id := range relatedOfKind(model, added, group) {
			if slices.Contains(want, id) {
				return true
			}
		}
	}
	return !known
}

// relatedOfKind lists what id is part of, of one kind.
func relatedOfKind(
	model inventory.Reader, id inventory.EntityID, kind inventory.Kind,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, target := range model.Related(
		id, inventory.PartOf, inventory.Outgoing) {
		if target.Kind == kind {
			out = append(out, target)
		}
	}
	return out
}

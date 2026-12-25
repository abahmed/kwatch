package pipeline

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A change kwatch did not see happen is still written in the cluster:
// an old ReplicaSet keeps the template of the release before, and the
// API server dates every write on the object itself. Missed changes are
// read back from there when kwatch starts, so a late start finds the
// change that broke something, not only what broke.

// maxUnseenEditAge is how old an edit may be and still be told as a
// change: an older write is history, not a cause of what fails now.
const maxUnseenEditAge = 7 * 24 * time.Hour

// A missedReader reads the last change of id from what the cluster still
// says about it. ok is false when nothing says it changed, or when the
// change cannot be told from something else: none is ever guessed.
type missedReader func(m missed, id inventory.EntityID) (
	inventory.Change, bool)

// missedKind says how the last change of a kind is read back. A kind may
// have several readers.
type missedKind struct {
	kind  inventory.Kind
	reads []missedReader
	// needs are the other kinds the readers look at. The kind waits
	// until all are listed, so nothing is missed or mistaken for lack of
	// them.
	needs []inventory.Kind
}

func (k missedKind) ready(synced func(inventory.Kind) bool) bool {
	for _, kind := range append([]inventory.Kind{k.kind}, k.needs...) {
		if !kindSynced(synced, kind) {
			return false
		}
	}
	return true
}

// missedKinds are the kinds whose changes are read back. To recover the
// changes of another kind, add a line here; a kind that needs its write
// time dated also goes in editedFields (package kube).
var missedKinds = []missedKind{
	{kube.KindSecret, []missedReader{editedValues}, podsAndSets},
	{kube.KindConfigMap, []missedReader{editedValues}, podsAndSets},
	{kube.KindDeployment, []missedReader{rolledOut, parked},
		[]inventory.Kind{kube.KindReplicaSet}},
	{kube.KindStatefulSet, []missedReader{parked}, nil},
	{kube.KindStatefulSet, []missedReader{rolledOut}, revisions},
	{kube.KindDaemonSet, []missedReader{rolledOut}, revisions},
	{kube.KindNetworkPolicy, []missedReader{editedSpec, createdLate},
		namespaces},
	{kube.KindQuota, []missedReader{editedSpec, createdLate}, namespaces},
	{kube.KindService, []missedReader{editedSpec, createdLate}, namespaces},
	{kube.KindRole, []missedReader{editedSpec}, nil},
	{kube.KindClusterRole, []missedReader{editedSpec}, nil},
	{kube.KindRoleBinding, []missedReader{editedSpec}, nil},
	{kube.KindClusterRoleBinding, []missedReader{editedSpec}, nil},
}

var (
	podsAndSets = []inventory.Kind{kube.KindPod, kube.KindReplicaSet}
	namespaces  = []inventory.Kind{kube.KindNamespace}
	revisions   = []inventory.Kind{kube.KindControllerRevision}
)

// missed is what the readers work with.
type missed struct {
	model inventory.Reader
	diff  ReleaseDiff
	now   time.Time
}

// ReleaseDiff is what changed between the templates of two ReplicaSets;
// ok is false when they cannot be compared.
type ReleaseDiff func(before, after inventory.EntityID) (
	fields []inventory.FieldChange, ok bool)

// EditedBeforeStart returns a Changed observation for every change the
// cluster still records and kwatch holds no change for, among the kinds
// that are listed. found are the downtime changes: an object already in
// it is left alone.
func EditedBeforeStart(
	model inventory.Reader, found []inventory.Observation,
	synced func(inventory.Kind) bool, diff ReleaseDiff, now time.Time,
) []inventory.Observation {
	due, _ := splitListed(missedKinds, synced)
	return missed{model: model, diff: diff, now: now}.of(due, found)
}

// splitListed parts the kinds that can be read back now from the ones
// still waiting for a list.
func splitListed(
	kinds []missedKind, synced func(inventory.Kind) bool,
) (due, waiting []missedKind) {
	for _, k := range kinds {
		if k.ready(synced) {
			due = append(due, k)
		} else {
			waiting = append(waiting, k)
		}
	}
	return due, waiting
}

// of reads back the changes of kinds, but not of an object in found.
func (m missed) of(
	kinds []missedKind, found []inventory.Observation,
) []inventory.Observation {
	known := map[inventory.EntityID]bool{}
	for _, observation := range found {
		known[observation.Entity] = true
	}
	var out []inventory.Observation
	for _, k := range kinds {
		for _, id := range m.model.Entities(k.kind) {
			if known[id] || !m.model.Exists(id) {
				continue
			}
			for _, read := range k.reads {
				if change, ok := read(m, id); ok {
					out = append(out, missedChange(id, change, m.now))
				}
			}
		}
	}
	return out
}

// missedChange is the observation of a change dated by the cluster and
// received now. The writer is not known.
func missedChange(
	id inventory.EntityID, change inventory.Change, now time.Time,
) inventory.Observation {
	change.Observed, change.Actor = now, EditedBeforeStartActor
	return inventory.Observation{
		Kind: inventory.Changed, Source: kube.ObservationSource,
		At: now, Entity: id, Change: change,
	}
}

// at is the time attribute name of id; zero when it has none.
func (m missed) at(id inventory.EntityID, name string) time.Time {
	attribute, ok := m.model.Attribute(id, name)
	if !ok {
		return time.Time{}
	}
	return attribute.Value.AsTime()
}

// unseen is the time attribute name of id when it can date a change:
// recent, not ahead of now, and not covered by a change in the model.
func (m missed) unseen(
	id inventory.EntityID, name string,
) (time.Time, bool) {
	at := m.at(id, name)
	if at.IsZero() || at.After(m.now) || m.now.Sub(at) > maxUnseenEditAge {
		return time.Time{}, false
	}
	// A recorded change dates the write to the second at least.
	return at, len(m.model.Changes(id, at.Truncate(time.Second))) == 0
}

// editedSpec dates the last write of an object's rules. What was written
// is not known, only that the fields kwatch reads were.
func editedSpec(m missed, id inventory.EntityID) (inventory.Change, bool) {
	at, ok := m.unseen(id, kube.AttrSpecEdited)
	return inventory.Change{At: at, Fields: []inventory.FieldChange{
		{Path: "spec", After: inventory.HiddenValue}}}, ok
}

// newNamespace is how long after its namespace an object still counts as
// part of the same install, not as something added to it.
const newNamespace = 10 * time.Minute

// createdLate tells the creation of an object that restricts others when
// its namespace was there before it.
func createdLate(m missed, id inventory.EntityID) (inventory.Change, bool) {
	at, ok := m.unseen(id, kube.AttrCreated)
	namespace := m.at(inventory.CoreID(
		kube.KindNamespace, "", id.Namespace), kube.AttrCreated)
	if !ok || namespace.IsZero() || at.Sub(namespace) < newNamespace {
		return inventory.Change{}, false
	}
	return inventory.Change{At: at, Created: true}, true
}

// parked dates the scale to zero of a workload: at zero replicas, the
// last write of its spec. A workload made at zero was never scaled down,
// and one already seen at zero before that write was not by it.
func parked(m missed, id inventory.EntityID) (inventory.Change, bool) {
	at, ok := m.unseen(id, kube.AttrSpecWritten)
	replicas, known := m.model.Attribute(id, kube.AttrReplicas)
	if !ok || !at.After(m.at(id, kube.AttrCreated).Add(time.Minute)) ||
		known && replicas.Since.Before(at) {
		return inventory.Change{}, false
	}
	return inventory.Change{At: at, Fields: []inventory.FieldChange{
		{Path: "spec.replicas", After: "0"}}}, true
}

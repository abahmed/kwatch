package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// This file keeps the degraded inputs true to a real cluster about the
// changes kwatch missed: what an informer still tells after a gap, and
// what the API server wrote on the objects.

// gapChanges are the changes an informer tells when it relists: one per
// object that is still there, holding the net difference. The time is
// the one the API server recorded; it is received at at.
func gapChanges(
	window []replay.Entry, s *relistState, at time.Time,
) []replay.Entry {
	net := map[inventory.EntityID]inventory.Observation{}
	var order []inventory.EntityID
	for i, en := range window {
		o := en.Observation
		if o.Kind != inventory.Changed || o.Change.Deleted ||
			s.removedAfter(o.Entity, i) {
			continue
		}
		before, seen := net[o.Entity]
		if !seen {
			order = append(order, o.Entity)
		} else {
			o.Change.Created = before.Change.Created
			o.Change.Fields = netFields(
				before.Change.Fields, o.Change.Fields)
		}
		net[o.Entity] = o
	}
	var out []replay.Entry
	for _, id := range order {
		o := net[id]
		if len(o.Change.Fields) == 0 && !o.Change.Created {
			continue
		}
		if o.Change.Created {
			o.Change.Fields = nil
		}
		o.At, o.Change.Observed = at, at
		out = append(out, replay.Entry{At: at, Observation: o})
	}
	return out
}

// netFields joins two edits of one object into the difference between
// its first and last state. A path edited back to what it was is gone.
func netFields(first, second []inventory.FieldChange,
) []inventory.FieldChange {
	out := append([]inventory.FieldChange(nil), first...)
	for _, field := range second {
		i := indexOfPath(out, field.Path)
		if i < 0 {
			out = append(out, field)
			continue
		}
		out[i].After = field.After
		if out[i].Before != "" && out[i].Before == out[i].After {
			out = append(out[:i], out[i+1:]...)
		}
	}
	return out
}

func indexOfPath(fields []inventory.FieldChange, path string) int {
	for i, field := range fields {
		if field.Path == path {
			return i
		}
	}
	return -1
}

// editAttributes is the attribute that dates an edit of each kind, from
// the managed fields the API server always keeps. Scenario objects are
// built without them, so a late start adds the time here.
var editAttributes = map[inventory.Kind]string{
	kube.KindSecret:             kube.AttrDataEdited,
	kube.KindConfigMap:          kube.AttrDataEdited,
	kube.KindNetworkPolicy:      kube.AttrSpecEdited,
	kube.KindQuota:              kube.AttrSpecEdited,
	kube.KindService:            kube.AttrSpecEdited,
	kube.KindRole:               kube.AttrSpecEdited,
	kube.KindClusterRole:        kube.AttrSpecEdited,
	kube.KindRoleBinding:        kube.AttrSpecEdited,
	kube.KindClusterRoleBinding: kube.AttrSpecEdited,
}

// dateEdits puts on every object the time of its last edit in entries,
// as a cluster would show it to a kwatch that starts at at.
func dateEdits(entries []replay.Entry, at time.Time) []replay.Entry {
	s := newRelistState()
	for i, en := range entries {
		s.fold(i, en.Observation)
	}
	last := map[inventory.EntityID]time.Time{}
	var order []inventory.EntityID
	for i, en := range entries {
		o := en.Observation
		if o.Kind != inventory.Changed || o.Change.Created ||
			o.Change.Deleted || s.removedAfter(o.Entity, i) {
			continue
		}
		if _, ok := last[o.Entity]; !ok {
			order = append(order, o.Entity)
		}
		last[o.Entity] = o.Change.At
	}
	var out []replay.Entry
	for _, id := range order {
		name, value := editTime(s, entries, id, last[id])
		if name == "" {
			continue
		}
		o := entries[s.latest[relistKey{kind: inventory.Observed,
			entity: id, source: informerSource}]].Observation
		attrs := map[string]inventory.Value{name: value}
		for k, v := range o.Attributes {
			attrs[k] = v
		}
		o.At, o.Attributes = at, attrs
		out = append(out, replay.Entry{At: at, Observation: o})
	}
	return out
}

// editTime is the attribute that dates the last edit of id, "" for a
// kind that shows none. A workload shows it at zero replicas only.
func editTime(
	s *relistState, entries []replay.Entry, id inventory.EntityID,
	at time.Time,
) (string, inventory.Value) {
	i, ok := s.latest[relistKey{kind: inventory.Observed, entity: id,
		source: informerSource}]
	if !ok {
		return "", inventory.Value{}
	}
	name := editAttributes[id.Kind]
	replicas, scaled := entries[i].Observation.Attributes[kube.AttrReplicas]
	count, _ := replicas.AsNumber()
	if scaled && count == 0 && id.Kind != kube.KindReplicaSet {
		name = kube.AttrSpecWritten
	}
	return name, inventory.Time(at)
}

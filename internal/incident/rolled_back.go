package incident

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
)

// replicasPath is the field a scale sets; it is no part of a release.
const replicasPath = "spec.replicas"

// RolledBack reports that change, a rollout of a workload, put back what
// earlier changes around the incident had changed: every field it set has
// the value from before one of them, and none of their edits is left. It
// reads the recorded values only; a change whose old value is not known
// is never called a rollback.
func (p Incident) RolledBack(change inventory.Change) bool {
	if !IsWorkload(change.Entity.Kind) {
		return false
	}
	set := map[string]string{}
	for _, f := range releaseFields(SafeChange(change)) {
		set[f.Path] = f.After
	}
	if len(set) == 0 || len(change.Fields) > maxChangeFields {
		return false
	}
	// Walk back in time: before holds the values from before the change
	// looked at, for every field changed since.
	before := map[string]string{}
	for _, c := range p.releasesBefore(change) {
		if c.Created || len(c.Fields) >= maxChangeFields {
			// Its fields may be cut: what was there before is not known.
			return false
		}
		for _, f := range releaseFields(c) {
			before[f.Path] = f.Before
		}
		if putsBack(set, before) {
			return true
		}
	}
	return false
}

// releaseFields are the fields c set that are part of a release.
func releaseFields(c inventory.Change) []inventory.FieldChange {
	return slices.DeleteFunc(slices.Clone(c.Fields),
		func(f inventory.FieldChange) bool { return f.Path == replicasPath })
}

// putsBack reports that set returns exactly the fields of before to
// their known old values.
func putsBack(set, before map[string]string) bool {
	if len(set) != len(before) {
		return false
	}
	for path, value := range set {
		if old, ok := before[path]; !ok || old == "" || old != value {
			return false
		}
	}
	return true
}

// releasesBefore are the known changes of change's object made before it,
// newest first.
func (p Incident) releasesBefore(
	change inventory.Change,
) []inventory.Change {
	known := p.Journal.Changes
	if p.Cause != nil && p.Cause.Change != nil {
		blamed := SafeChange(*p.Cause.Change)
		if !slices.ContainsFunc(known, sameChange(blamed)) {
			known = append(slices.Clone(known), blamed)
		}
	}
	var out []inventory.Change
	for _, c := range known {
		if c.Entity == change.Entity && c.At.Before(change.At) {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b inventory.Change) int {
		return b.At.Compare(a.At)
	})
	return out
}

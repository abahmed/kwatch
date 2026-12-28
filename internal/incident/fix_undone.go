package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// EndedBy is the change an occurrence recovered after, kept so that a
// later change that puts the old values back is recognised. The values
// are hashed.
type EndedBy struct {
	On inventory.EntityID
	At time.Time
	// Before is each field's value from before the change, hashed.
	Before map[string]string
}

// endedBy is the change to a workload that p recovered after, or nil.
// Without every old value a later change cannot be judged, so such a
// change is not kept.
func endedBy(p *Incident) *EndedBy {
	c := p.FixedBy
	if c == nil || p.Fix == FixNodeReplaced || !IsWorkload(c.Entity.Kind) ||
		len(c.Fields) > maxChangeFields {
		return nil
	}
	if after := p.wordedAfter(); after != nil && !after.is(*c) {
		// The occurrence names another change: an undo of this one would
		// be told as an undo of that.
		return nil
	}
	return EndedByChange(*c)
}

// EndedByChange keeps what c replaced, or is nil when an old value is not
// known.
func EndedByChange(c inventory.Change) *EndedBy {
	before := map[string]string{}
	for _, f := range releaseFields(SafeChange(c)) {
		if f.Before == "" {
			return nil
		}
		before[f.Path] = causeHash(f.Before)
	}
	if len(before) == 0 {
		return nil
	}
	return &EndedBy{On: c.Entity, At: c.At, Before: before}
}

// undoneBy is the change that put back, before p began to fail, every
// value the change o recovered after had replaced; nil when none did. Only
// the newest change of those fields counts: an undo that was itself put
// right again is not why p fails.
func (p Incident) undoneBy(o Occurrence) *inventory.Change {
	if o.Ended == nil {
		return nil
	}
	until := p.Onset()
	if until.IsZero() {
		until = p.Opened
	}
	// The change that broke it and the first failure may be seen in the
	// same second.
	asked := inventory.Change{Entity: o.Ended.On, At: until.Add(time.Second)}
	for _, c := range p.releasesBefore(asked) {
		switch {
		case !c.At.After(o.Ended.At), c.Created,
			len(c.Fields) >= maxChangeFields:
			// Older than the fix, or its fields may be cut: what it
			// changed is not known.
			return nil
		case undoes(c, o.Ended.Before):
			return &c
		case touches(c, o.Ended.Before):
			return nil
		}
	}
	return nil
}

// touches reports that c sets any of the fields of before.
func touches(c inventory.Change, before map[string]string) bool {
	return slices.ContainsFunc(c.Fields,
		func(f inventory.FieldChange) bool {
			_, ok := before[f.Path]
			return ok
		})
}

// undoes reports that c sets exactly the fields of before, each to the
// value before holds the hash of.
func undoes(c inventory.Change, before map[string]string) bool {
	fields := releaseFields(c)
	return len(fields) == len(before) && !slices.ContainsFunc(fields,
		func(f inventory.FieldChange) bool {
			return before[f.Path] != causeHash(f.After)
		})
}

// LastFixUndone is the change that undid the one the previous occurrence
// recovered after, or nil.
func (p Incident) LastFixUndone() *inventory.Change {
	o, ok := p.LastOccurrence()
	if !ok {
		return nil
	}
	return p.undoneBy(o)
}

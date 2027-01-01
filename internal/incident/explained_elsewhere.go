package incident

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// revisedPrefix opens the timeline note of a failure that left with a
// revised cause; revisedBy names the root that explains it now.
const (
	revisedPrefix = "cause revised: "
	revisedBy     = " is now explained by "
)

// revisedNote is the timeline note of a failure of entity that root
// explains now.
func revisedNote(entity, root inventory.EntityID) string {
	return revisedPrefix + describe(entity) + revisedBy + describe(root)
}

// ExplainedElsewhere names the root that explains the incident's own
// root, or the root of its cause, now: the latest word of its timeline
// on that object is that it left with a revised cause, and it is no
// member again. Writers then do not say the workload fails on its own.
// "" when neither left.
func (p Incident) ExplainedElsewhere() string {
	ids := []inventory.EntityID{p.Root}
	if p.Cause != nil && p.Cause.Root != p.Root {
		ids = append(ids, p.Cause.Root)
	}
	for _, id := range ids {
		if by := p.revisedTo(id); by != "" {
			return by
		}
	}
	return ""
}

// revisedTo is the root the latest note on id says explains it now, or
// "" when the latest note is of id failing or recovering here, or id
// fails here now.
func (p Incident) revisedTo(id inventory.EntityID) string {
	for key, f := range p.Members {
		if key.Entity == id && !f.Advisory {
			return ""
		}
	}
	prefix := revisedPrefix + describe(id) + revisedBy
	for i := len(p.Timeline) - 1; i >= 0; i-- {
		e := p.Timeline[i]
		if by, ok := strings.CutPrefix(e.Text, prefix); ok {
			return by
		}
		if e.Entity != nil && *e.Entity == id {
			return ""
		}
	}
	return ""
}

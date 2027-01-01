package pipeline

import (
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// objectNames are the names of the objects p is about: its root,
// subject and cause, its members and the objects it groups, serves or
// affects. kwatch's own words about p (steps, account, cause line)
// name them, and redaction keeps them there: a generated name ("csi-"
// and a hash) can look like a random secret, and the API shows it to
// anyone who lists the object.
func objectNames(p incident.Incident) []string {
	ids := []inventory.EntityID{p.Root, p.Subject}
	if p.Cause != nil {
		ids = append(ids, p.Cause.Root)
	}
	for key := range p.Members {
		ids = append(ids, key.Entity)
	}
	ids = append(ids, p.Merged...)
	ids = append(ids, p.Serving...)
	ids = append(ids, p.Impact...)
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id.Name != "" {
			out = append(out, id.Name)
		}
	}
	return out
}

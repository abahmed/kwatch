package dashboard

import (
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/redact"
)

// objectNames are the names of the objects p is about: its root,
// subject and cause, its members and the objects it groups, serves or
// affects. kwatch's own words about p (title, cause, steps, account)
// name them, and redaction keeps them there, as the pipeline does
// when it stores them: a generated name ("csi-" and a hash) can look
// like a random secret, and a list row shows the root's name in its
// own field anyway.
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

// namedText is red(text) for kwatch's own words about p, done again
// with the names of p's objects kept when red redacted something. red
// is cached and almost never redacts a title, so the names cost
// nothing on the common path.
func namedText(
	p incident.Incident, text string, red func(string) string,
) string {
	out := red(text)
	if !strings.Contains(out, redact.Placeholder) {
		return out
	}
	return redact.EvidenceKeepingNames(text, objectNames(p))
}

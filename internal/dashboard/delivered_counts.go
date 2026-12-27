package dashboard

import (
	"slices"

	"github.com/abahmed/kwatch/internal/incident"
)

// resultCarried is the trail's word for a message that went out inside
// another incident's message.
const resultCarried = "carried"

// deliveredOnly makes the items whose sends all failed count as not
// alerted: "alerted" is only for a send a channel accepted. An item
// whose send record kwatch no longer holds counts as it was decided.
func (s *Server) deliveredOnly(
	items []incident.Incident,
) []incident.Incident {
	t := s.sources.trail.Load()
	if t == nil {
		return items
	}
	trail := *t
	out := slices.Clone(items)
	for i, p := range out {
		sends := trail(p.ID)
		if len(sends) > 0 && !slices.ContainsFunc(sends,
			func(a DeliveryAttempt) bool {
				return a.Result == deliveredOK || a.Result == resultCarried
			}) {
			out[i] = p.WithoutDelivery()
		}
	}
	return out
}

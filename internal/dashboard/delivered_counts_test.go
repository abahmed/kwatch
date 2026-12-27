package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

// An issue whose every send failed is not counted as alerted.
func TestDeliveredOnlyCountsAcceptedSends(t *testing.T) {
	s := &Server{}
	trail := deliveryTrailSource(func(id string) []DeliveryAttempt {
		switch id {
		case "failed":
			return []DeliveryAttempt{{Result: "failed"}}
		case "ok":
			return []DeliveryAttempt{{Result: "failed"}, {Result: "ok"}}
		case "carried":
			return []DeliveryAttempt{{Result: "carried"}}
		}
		return nil
	})
	s.sources.trail.Store(&trail)
	var items []incident.Incident
	for _, id := range []string{"failed", "ok", "carried", "unknown"} {
		items = append(items, incident.Incident{ID: id,
			Announced: testEpoch})
	}

	got := s.deliveredOnly(items)

	assert.True(t, got[0].Untold())
	for _, p := range got[1:] {
		assert.False(t, p.Untold(), p.ID)
	}
	assert.False(t, items[0].Untold(), "the view is left alone")
}

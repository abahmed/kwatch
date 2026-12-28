package dashboard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// "Alerted" is counted only with an accepted send or a saved thread on
// record, also for an incident restored after a restart; without either
// the announced issue is confirmed, not "nobody was alerted".
func TestAlertedNeedsProof(t *testing.T) {
	m := incident.NewManager(incident.Config{}, nil)
	var records []incident.Record
	for _, id := range []string{"none", "sent", "failed", "thread"} {
		records = append(records, incident.Record{ID: id,
			State: incident.Open, Tier: incident.Notify,
			Opened: testEpoch.Add(-time.Hour), Announced: testEpoch,
			ToldKnown: true})
	}
	m.Restore(records, testEpoch)
	items := m.Incidents()

	s := &Server{}
	trail := deliveryTrailSource(func(id string) []DeliveryAttempt {
		switch id {
		case "sent":
			return []DeliveryAttempt{{Result: "ok", At: testEpoch}}
		case "failed":
			return []DeliveryAttempt{{Result: "failed", At: testEpoch}}
		}
		return nil
	})
	s.sources.trail.Store(&trail)
	s.SetDeliveryThreads(func() map[string]bool {
		return map[string]bool{"thread": true}
	})

	days := insightDays(items, testEpoch, time.UTC, s.proof())
	today := days[len(days)-1]

	assert.Equal(t, 4, today.Opened)
	assert.Equal(t, 2, today.Unproven)
	assert.Zero(t, today.Untold)

	none := &Server{}
	days = insightDays(items, testEpoch, time.UTC, none.proof())
	assert.Equal(t, 4, days[len(days)-1].Unproven)
}

// sentTrail records an accepted send at every opening of items.
func sentTrail(s *Server, items ...incident.Incident) *Server {
	trail := deliveryTrailSource(func(id string) []DeliveryAttempt {
		var out []DeliveryAttempt
		for _, p := range items {
			if p.ID != id {
				continue
			}
			at := openings(p)
			for _, o := range p.History {
				at = append(at, o.Opened)
			}
			for _, t := range at {
				out = append(out,
					DeliveryAttempt{Result: deliveredOK, At: t})
			}
		}
		return out
	})
	s.sources.trail.Store(&trail)
	return s
}

// A "carried" entry proves only with an accepted send of its carrier
// around that time.
func TestCarriedCountsWithItsCarrier(t *testing.T) {
	ok := func(at time.Duration) []DeliveryAttempt {
		return []DeliveryAttempt{{Result: deliveredOK,
			At: testEpoch.Add(at)}}
	}
	cases := []struct {
		name, carrier string
		sends         []DeliveryAttempt
		want          bool
	}{
		{"accepted", "roll-up", ok(time.Second), true},
		{"digest window", "digest", ok(35 * time.Minute), true},
		{"never sent", "roll-up", nil, false},
		{"refused", "roll-up", []DeliveryAttempt{{Result: "failed",
			At: testEpoch}}, false},
		{"an earlier one", "roll-up", ok(-time.Hour), false},
		{"a later one", "startup summary", ok(time.Hour), false},
	}
	p := testIncident("a", "shop", 0)
	for _, c := range cases {
		s := &Server{}
		reads := 0
		s.SetDeliveryTrail(func(id string) []DeliveryAttempt {
			reads++
			if id == notification.CarrierTrailKey(c.carrier) {
				return c.sends
			}
			return []DeliveryAttempt{{Result: carriedResult,
				Carrier: c.carrier, At: testEpoch}}
		})
		proven := s.proof()
		got := proven(p, p.Opened, time.Time{})
		assert.Equal(t, c.want, got, c.name)
		assert.Equal(t, c.want, proven(p, p.Opened, time.Time{}), c.name)
		assert.Equal(t, 2, reads, "%s: each key once", c.name)
	}
}

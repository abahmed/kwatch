package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// splitInto is the resolve of a chat-told crash whose failures left it
// for causes of their own, which the incidents of roots hold now.
func splitInto(roots ...inventory.EntityID) incident.Decision {
	p := crashIncident()
	p.Members = nil
	p.State, p.Resolved = incident.Resolved, revisionNow
	p.Moved = incident.Moved{Apart: roots}
	return incident.Decision{Action: incident.Resolve, Incident: p,
		Reason: incident.ReasonApart}
}

// A split names where its failures went and never says that anything is
// healthy or recovered.
func TestSplitNoteNamesWhereTheFailuresWent(t *testing.T) {
	deployment := func(ns, name string) inventory.EntityID {
		return inventory.CoreID(kube.KindDeployment, ns, name)
	}
	cases := []struct {
		roots []inventory.EntityID
		want  string
	}{
		{[]inventory.EntityID{deployment("shop", "api")},
			"They are now part of the incident of api in shop."},
		{[]inventory.EntityID{deployment("shop", "api"),
			deployment("shop", "web")},
			"They are now part of the incidents of api and web in shop."},
		{[]inventory.EntityID{deployment("shop", "api"),
			deployment("store", "cart"),
			inventory.CoreID(explain.KindFailureSignature, "",
				"error: the search index is not available")},
			"They are now part of the incidents of api in shop, " +
				"cart in store and workloads failing with another " +
				"error."},
	}
	for _, tc := range cases {
		msg := Writer{}.Write(splitInto(tc.roots...), revisionNow)
		assert.Equal(t, "Split: the failures of this incident now have "+
			"their own causes and are not resolved.", msg.Title)
		assert.Contains(t, msg.Note, tc.want)
		assert.Equal(t, notification.MarkerStopped, msg.Marker)
		for _, word := range []string{"healthy", "recovered"} {
			assert.NotContains(t, msg.Note, word)
		}
	}
}

// Failures back soon after a split are failing again, but not "after it
// recovered": nothing recovered.
func TestFailingAgainAfterASplitClaimsNoRecovery(t *testing.T) {
	d := returnedAfter(12*time.Minute, "")
	d.Incident.History[0].Split = true
	msg := Writer{}.Write(d, writerNow.Add(time.Minute))
	assert.Contains(t, msg.Note, "is failing again")
	assert.NotContains(t, msg.Note, "recovered")
}

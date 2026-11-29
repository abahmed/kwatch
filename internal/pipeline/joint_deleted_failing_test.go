package pipeline

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A resolve whose failing object was deleted before it recovered is no
// recovery: it is never named under the joint "recovered" message.
func TestEngineJointRecoveryLeavesDeletedWhileFailingAlone(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	e, seen := rollupHarness(t, now)
	gone := resolved("gone", true)
	gone.Reason = incident.ReasonDeletedWhileFailing
	gone.Incident.DeletedFailing = inventory.EntityID{Kind: kube.KindJob,
		Namespace: "shop", Name: "migrate"}

	e.announcer.announce(context.Background(), now, []incident.Decision{
		resolved("a", true), resolved("b", true), gone})

	for _, m := range own(*seen) {
		if strings.Contains(m.Note, "gone in shop") &&
			strings.Contains(m.Note, "a in shop") {
			t.Fatalf("grouped with the recoveries: %q", m.Note)
		}
	}
	if len(own(*seen)) != 2 {
		t.Fatalf("want the joint recovery and its own resolve, got %+v",
			*seen)
	}
}

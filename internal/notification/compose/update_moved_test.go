package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A member that left while its object still fails moved to another
// incident or was reworded: the update does not call it recovered. A
// member that recovered twice in one batch is named once.
func TestUpdateNamesNoMoveAsRecoveryAndNoMemberTwice(t *testing.T) {
	p := badRollout()
	p.Revision = 2
	cart := inventory.CoreID(kube.KindService, "shop", "cart")
	moved := inventory.CoreID(kube.KindPod, "shop", "search-0")
	p.Timeline = []incident.Event{
		{At: at(2, 20), Text: "Container is crash looping " +
			"(container shop/service-b-7d9f/app)"},
		{At: at(9, 0), Text: incident.RecoveredPrefix +
			"Service has no ready backends (service shop/cart)",
			Entity: aboutEntity(cart)},
		{At: at(9, 0), Text: incident.RecoveredPrefix +
			"Service is degraded (service shop/cart)",
			Entity: aboutEntity(cart)},
		{At: at(9, 0), Text: incident.RecoveredPrefix +
			"Init container keeps crashing (pod shop/search-0)",
			Entity: aboutEntity(moved), StillFailing: true},
	}
	p.Reported, p.ReportedKnown = 1, true
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: "material change"}

	short := Writer{}.Write(d, at(9, 0)).Short

	if strings.Contains(short, "search-0") {
		t.Fatalf("a member that still fails is named as recovered: %q",
			short)
	}
	want := "🔴 Service cart has recovered; service-b in shop still has " +
		"one open failure."
	if short != want {
		t.Fatalf("short = %q, want %q", short, want)
	}
}

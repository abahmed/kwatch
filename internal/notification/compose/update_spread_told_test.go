package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// toldSpreadUpdate is an update of badRollout whose last message told
// that a container of checkout crashes. Since then checkout lost a
// replica (only availability is new about it) and service cart, never
// told, lost its backends. With orders, orders loses a replica too.
func toldSpreadUpdate(orders bool) string {
	p := badRollout()
	checkout := inventory.CoreID(kube.KindDeployment, "shop", "checkout")
	crash := detection.Finding{
		Entity: inventory.CoreID(kube.KindContainer, "shop",
			"checkout-7d9f-a/app"),
		Reason: "CrashLoopBackOff", Severity: detection.Warning,
		Since: at(3, 0), Summary: "Container is crash looping",
	}
	ready := detection.Finding{Entity: checkout,
		Reason: "DeploymentUnavailable", Severity: detection.Warning,
		Since: at(7, 0), Summary: "1 of 2 replicas are ready"}
	cart := spreadFinding("cart", 7)
	for _, s := range []detection.Finding{crash, ready, cart} {
		p.Members[s.Key()] = s
	}
	more := ready
	more.Entity = inventory.CoreID(kube.KindDeployment, "shop", "orders")
	p.Revision = 2
	p.Timeline = []incident.Event{
		{At: at(2, 20), Text: "Container is crash looping " +
			"(container shop/service-b-7d9f/app)"},
		{At: at(3, 0), Text: crash.Summary +
			" (container shop/checkout-7d9f-a/app)",
			Entity: aboutEntity(crash.Entity)},
		{At: at(7, 0), Text: ready.Summary + " (deployment shop/checkout)",
			Entity: aboutEntity(checkout)},
		{At: at(7, 0), Text: cart.Summary + " (service shop/cart)",
			Entity: aboutEntity(cart.Entity)},
	}
	if orders {
		p.Members[more.Key()] = more
		p.Timeline = append(p.Timeline, incident.Event{At: at(7, 0),
			Text:   more.Summary + " (deployment shop/orders)",
			Entity: aboutEntity(more.Entity)})
	}
	p.Reported, p.ReportedKnown = 2, true
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonMaterialChange}
	return Writer{}.Write(d, at(8, 0)).Note
}

// An app the thread was told fails is never "now also" affected: the
// subject is still affecting it, its new availability is said of it,
// and only apps never told are listed as the failure spreading.
func TestSpreadNamesOnlyUntoldApps(t *testing.T) {
	note := toldSpreadUpdate(false)

	if strings.Contains(note, "also affecting checkout") ||
		strings.Contains(note, "and checkout") {
		t.Fatalf("checkout was told already: %s", note)
	}
	if !strings.Contains(note, "service-b in shop is still affecting "+
		"checkout: it now has 1 of 2 replicas ready.") {
		t.Fatalf("checkout's availability is news: %s", note)
	}
	if !strings.Contains(note,
		"It is now also affecting service cart") {
		t.Fatalf("cart was never told: %s", note)
	}
}

// A group of apps in one state, some told and some not, names only the
// untold ones as reached and says the state of all of them once.
func TestSpreadMixedGroupSaysTheStateOnce(t *testing.T) {
	note := toldSpreadUpdate(true)

	want := "service-b in shop is now also affecting orders: checkout " +
		"and orders now have 1 of 2 replicas ready."
	if !strings.Contains(note, want) {
		t.Fatalf("want %q in: %s", want, note)
	}
}

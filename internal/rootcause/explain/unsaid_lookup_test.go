package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// BusyBox says "bad address" for a name that does not exist and for a
// DNS server that does not answer. Two programs that each call something
// else and print it do not show the cluster DNS failing: its servers
// are ready and are not blamed.
func TestALookupThatDoesNotSayWhyBlamesNoDNSServer(t *testing.T) {
	f := newFixture(t)
	for _, server := range f.workload("kube-system", "coredns", 2) {
		f.setAttrs(server, attrs{kube.AttrReady: inventory.Bool(true)})
	}
	var failing []inventory.EntityID
	for _, name := range []string{"cart", "invoices"} {
		pod := f.workload(name, name, 1)[0]
		f.fail(containerOf(pod), "CrashLoop", failingH, 2,
			"wget: bad address 'db:8080'")
		failing = append(failing, containerOf(pod))
	}
	e := f.explain()
	for _, id := range failing {
		if c, ok := e.CauseOf(id); ok &&
			c.Root.Namespace == "kube-system" {
			t.Fatalf("%s blamed on %s (%s)", id, c.Root, c.Row)
		}
	}
}

package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// Workloads crash dialing the same Service while kwatch cannot read
// Services or endpoint slices. Go writes the ClusterIP or the short
// name, which the signature turns into "<ip>" or "pg:#": the error is
// still a call into the cluster, so the signature is held back as it
// is for the .svc name.
func TestSignatureOfAClusterCallIsHeldWhenServicesAreHidden(t *testing.T) {
	for _, line := range []string{
		"panic: failed to load ledger: dial tcp " +
			"pg.data.svc.cluster.local:5432: connect: connection refused",
		"panic: failed to load ledger: dial tcp 10.96.4.7:5432: " +
			"connect: connection refused",
		"panic: failed to load ledger: dial tcp pg:5432: connect: " +
			"connection refused",
	} {
		f := newFixture(t)
		var first inventory.EntityID
		for _, name := range []string{"orders", "billing", "search"} {
			for _, pod := range f.workload("shop", name, 1) {
				c := containerOf(pod)
				f.failError(c, detection.ModeCrashLoop, line)
				if first.Name == "" {
					first = c
				}
			}
		}
		e := Explain(hide(f.snapshot(), callKinds...))
		if c, ok := e.CauseOf(first); ok &&
			c.Root.Kind == KindFailureSignature {
			t.Errorf("%q: the signature is stated while Services "+
				"are hidden", line)
		}
	}
}

// The error as written decides: a call to an outside host is no call
// into the cluster, and localhost is the pod itself.
func TestClusterCallReadFromTheWrittenError(t *testing.T) {
	for line, want := range map[string]bool{
		"dial tcp pg:5432: connect: connection refused":        true,
		"dial tcp 10.96.4.7:5432: connect: connection refused": true,
		"dial tcp db.example.com:5432: connection refused":     false,
		"dial tcp 52.1.2.3:443: i/o timeout":                   false,
		"dial tcp localhost:5432: connect: connection refused": false,
		"panic: license check failed for tenant 7":             false,
	} {
		if got := callsClusterHost(line); got != want {
			t.Errorf("callsClusterHost(%q) = %v, want %v", line, got,
				want)
		}
	}
}

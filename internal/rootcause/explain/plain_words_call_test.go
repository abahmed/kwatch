package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A program that says in plain words that it cannot connect to a Service
// is linked to the failing pods behind it, like one that prints a socket
// error.
func TestPlainWordsOfAFailedCallNameTheBackend(t *testing.T) {
	for _, line := range []string{
		"dial tcp db:8080: connection refused",
		"error: cannot connect to db:8080",
		"Can't connect to db:8080",
		"Can't reach database server at db:8080",
		"failed to reach http://db:8080/health",
	} {
		if got := plainCallCause(t, line); got != "db" {
			t.Errorf("%q blames %q, want db", line, got)
		}
	}
	// Reading a file is no call.
	if got := plainCallCause(t, "cannot open db:8080"); got == "db" {
		t.Error("a file error is linked to the Service")
	}
}

// plainCallCause is the name blamed for an api that crashes with line
// while the pods behind Service db crash.
func plainCallCause(t *testing.T, line string) string {
	t.Helper()
	f := newFixture(t)
	node := f.nodes("zone-a", "n1")[0]
	db := f.workload("shop", "db", 1, node)[0]
	service := inventory.CoreID(kube.KindService, "shop", "db")
	f.add(service)
	f.relate(service, inventory.Selects, db)
	f.failError(containerOf(db), detection.ModeCrashLoop,
		"fatal: data directory is corrupted")
	api := containerOf(f.workload("shop", "api", 1, node)[0])
	f.failError(api, detection.ModeCrashLoop, line)
	c, _ := f.explain().CauseOf(api)
	return c.Root.Name
}

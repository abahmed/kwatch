package metrics

import (
	"strings"
	"testing"
)

func TestReplicaRepairMetricIsBounded(t *testing.T) {
	r := &Registry{}
	r.IncReplicaRepair("disk_replaced")
	r.IncReplicaRepair("disk_replaced")
	r.IncReplicaRepair("pod_force_deleted")
	r.IncReplicaRepair("some error text")
	text := scrape(t, r)

	for _, want := range []string{
		`kwatch_replica_repairs_total{action="disk_replaced"} 2`,
		`kwatch_replica_repairs_total{action="pod_force_deleted"} 1`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "some error text") {
		t.Fatal("unbounded value became a label")
	}
}

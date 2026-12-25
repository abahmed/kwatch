package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
)

// While Services are unreadable, a name that only the cluster resolves
// must not be called an outside host.
func TestClusterEndpointReadsClusterNames(t *testing.T) {
	for name, want := range map[string]bool{
		"postgres:5432":             true,
		"postgres.shop.svc:5432":    true,
		"db.shop.svc.cluster.local": true,
		"10.96.14.7:5432":           true,
		"db.example.com:5432":       false,
		"203.0.113.10:443":          false,
	} {
		id := inventory.EntityID{Kind: KindExternalEndpoint, Name: name}
		if got := clusterEndpoint(id); got != want {
			t.Errorf("%s in the cluster = %v, want %v", name, got, want)
		}
	}
}

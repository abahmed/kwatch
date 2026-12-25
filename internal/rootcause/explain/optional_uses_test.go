package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A Secret the pod marks optional is not why it fails when it does not
// exist; without the mark it is.
func TestAbsentOptionalSecretExplainsNothing(t *testing.T) {
	for _, optional := range []bool{false, true} {
		f := newFixture(t)
		pods := f.workload("shop", "api", 1)
		secret := inventory.CoreID(kube.KindSecret, "shop", "api-tls")
		f.relate(pods[0], inventory.References, secret)
		if optional {
			f.setAttrs(pods[0], attrs{
				kube.AttrOptionalRefs: inventory.Text("secret/api-tls")})
		}
		f.fail(containerOf(pods[0]), "CreateError.Config", failingH, 2,
			"cannot start")
		c, ok := f.explain().CauseOf(containerOf(pods[0]))
		if blamed := ok && c.Root == secret; blamed == optional {
			t.Fatalf("optional %v: blamed %v", optional, blamed)
		}
	}
}

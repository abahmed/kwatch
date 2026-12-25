package explain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A deletion in a namespace that was itself deleted and made again since is
// no change of the objects that live there now.
func TestChangesOfAnEarlierNamespaceAreForgotten(t *testing.T) {
	for name, tc := range map[string]struct {
		created time.Duration
		want    time.Duration
	}{
		"the namespace is older":   {-time.Hour, 0},
		"the namespace is younger": {5 * time.Minute, 5 * time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			ns := inventory.CoreID(kube.KindNamespace, "", "shop")
			f.add(ns)
			f.setAttrs(ns, map[string]inventory.Value{
				kube.AttrCreated: inventory.Time(t0.Add(tc.created))})
			secret := inventory.CoreID(kube.KindSecret, "shop", "creds")

			since := newView(f.snapshot()).inThisNamespace(secret, t0)

			assert.Equal(t, t0.Add(tc.want), since.UTC())
		})
	}
}

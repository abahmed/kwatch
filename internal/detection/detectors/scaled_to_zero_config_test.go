package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// configRoutedShop is shop/api at zero, routed to only by a file that the
// pod gw reads.
func configRoutedShop(
	route string, pod map[string]inventory.Value,
) (*inventory.Model, inventory.EntityID) {
	m := newTestModel()
	api := newID(kube.KindDeployment, "shop", "api")
	put(m, api, t0.Add(-10*time.Minute), map[string]inventory.Value{
		kube.AttrReplicas:       inventory.Number(0),
		kube.AttrTemplateLabels: inventory.Text("app=api"),
		kube.AttrSpecWritten:    inventory.Time(t0.Add(-10 * time.Minute)),
	})
	put(m, newID(kube.KindService, "shop", "api"), t0.Add(-time.Hour),
		map[string]inventory.Value{
			kube.AttrSelector:    inventory.Text("app=api"),
			kube.AttrServiceType: inventory.Text("ClusterIP")})
	cm := newID(kube.KindConfigMap, "shop", "routes")
	put(m, cm, t0.Add(-time.Hour), map[string]inventory.Value{
		kube.AttrConfigRoutes: inventory.Text(route)})
	gw := newID(kube.KindPod, "shop", "gw")
	put(m, gw, t0.Add(-time.Hour), pod)
	link(m, gw, inventory.References, cm)
	return m, api
}

func TestAScaledToZeroWorkloadAGatewayFileStillRoutesTo(t *testing.T) {
	running := map[string]inventory.Value{
		kube.AttrPhase: inventory.Text("Running")}
	m, api := configRoutedShop("app.yml=API_HOST|shop/api", running)
	got := detectZero(m, api)
	require.Len(t, got, 1)
	assert.Equal(t, "Is scaled to 0 but gw still routes traffic to it via "+
		"Service api (app.yml in ConfigMap routes)", got[0].Summary)
}

func TestARouteNobodyFollowsDoesNotCount(t *testing.T) {
	for name, c := range map[string]struct {
		route string
		pod   map[string]inventory.Value
	}{
		"no pod runs": {"app.yml=shop/api", nil},
		"the variable is set": {"app.yml=API_HOST|shop/api",
			map[string]inventory.Value{
				kube.AttrPhase:      inventory.Text("Running"),
				kube.AttrAddressEnv: inventory.Text("API_HOST")}},
		"another Service": {"app.yml=shop/other",
			map[string]inventory.Value{
				kube.AttrPhase: inventory.Text("Running")}},
	} {
		m, api := configRoutedShop(c.route, c.pod)
		assert.Empty(t, detectZero(m, api), name)
	}
}

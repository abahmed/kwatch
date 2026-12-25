package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestServiceAddressReadsAWrongAddressFromTheSettings(t *testing.T) {
	const (
		other = "CATALOG_ADDR=shop/catalog:3550"
		wrong = "has a wrong address in its setting CATALOG_ADDR: "
	)
	for name, tc := range map[string]struct {
		setting, neighbour, ports string
		headless                  bool
		age                       time.Duration
		want                      string
	}{
		"right": {other, "", "3550/TCP->8080", false, time.Hour, ""},
		"a port it lacks": {"CATALOG_ADDR=shop/catalog:3551", "",
			"3550/TCP->8080", false, time.Hour, wrong +
				"Service catalog serves port 3550, not 3551"},
		"just deployed": {"CATALOG_ADDR=shop/catalog:3551", "",
			"3550/TCP->8080", false, time.Minute, ""},
		"headless, any port passes": {"CATALOG_ADDR=shop/catalog:3551",
			"", "3550/TCP->8080", true, time.Hour, ""},
		"no port named": {"CATALOG_HOST=shop/catalog", "",
			"3550/TCP->8080", false, time.Hour, ""},
		"another workload spells it right": {
			"CATALOG_ADDR=shop/catalogue:3550", other, "3550/TCP->8080",
			false, time.Hour, wrong + "Service catalogue does not " +
				"exist, while web-1 uses catalog"},
		"an optional name nobody else has": {
			"ASSISTANT_ADDR=shop/assistant:80", other, "3550/TCP->8080",
			false, time.Hour, ""},
	} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel()
			at := t0.Add(-tc.age)
			put(m, inventory.CoreID(kube.KindService, "shop", "catalog"),
				at, map[string]inventory.Value{
					kube.AttrPorts:    inventory.Text(tc.ports),
					kube.AttrHeadless: inventory.Bool(tc.headless)})
			pod := func(name, settings string) inventory.EntityID {
				id := inventory.CoreID(kube.KindPod, "shop", name)
				put(m, id, at, map[string]inventory.Value{
					kube.AttrPhase:           inventory.Text("Running"),
					kube.AttrCreated:         inventory.Time(at),
					kube.AttrServiceSettings: inventory.Text(settings)})
				return id
			}
			pod("web-1", tc.neighbour)
			id := pod("checkout-1", tc.setting)
			got := ""
			for _, f := range (ServiceAddress{}).Detect(
				testDetectorContext(m, t0), entityOf(m, id)) {
				got = f.Summary
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

// A drain gives an old revision a new pod: its address is old news.
func TestAWrongAddressIsNewsOnlyWhileItsRevisionIsNew(t *testing.T) {
	for age, want := range map[time.Duration]detection.Normality{
		10 * time.Minute: detection.NormalUnjudged,
		48 * time.Hour:   detection.NormalUsual,
	} {
		m := newTestModel()
		put(m, inventory.CoreID(kube.KindService, "shop", "catalog"), t0,
			map[string]inventory.Value{
				kube.AttrPorts: inventory.Text("3550/TCP->8080")})
		rs := inventory.CoreID(kube.KindReplicaSet, "shop", "checkout-1")
		put(m, rs, t0, map[string]inventory.Value{
			kube.AttrCreated: inventory.Time(t0.Add(-age))})
		pod := inventory.CoreID(kube.KindPod, "shop", "checkout-1-a")
		put(m, pod, t0, map[string]inventory.Value{
			kube.AttrPhase:   inventory.Text("Running"),
			kube.AttrCreated: inventory.Time(t0.Add(-6 * time.Minute)),
			kube.AttrServiceSettings: inventory.Text(
				"CATALOG_ADDR=shop/catalog:3551")})
		link(m, pod, inventory.OwnedBy, rs)

		got := (ServiceAddress{}).Detect(
			testDetectorContext(m, t0), entityOf(m, pod))

		if assert.Len(t, got, 1) {
			assert.Equal(t, want, got[0].Normal)
		}
	}
}

// The gateway answers every request, one of them from the wrong program.
func TestAGatewayRouteToAnotherRoutesServiceIsReported(t *testing.T) {
	for route, want := range map[string]string{
		"f=order||shop/food|shop/order|shared": "routes order to Service " +
			"food, while no route leads to Service order (ConfigMap gw)",
		"f=order||shop/gone|shop/order|": "routes order to Service gone, " +
			"which does not exist, while no route leads to Service order " +
			"(ConfigMap gw)",
		"f=order||shop/food|shop/order|":                "",
		"f=order||shop/food|shop/absent|shared":         "",
		"f=order|FOOD_HOST|shop/food|shop/order|shared": "",
		"f=order|OTHER_HOST|shop/food|shop/order|shared": "routes order " +
			"to Service food, while no route leads to Service order " +
			"(ConfigMap gw)",
	} {
		m := newTestModel()
		for _, name := range []string{"food", "order"} {
			put(m, inventory.CoreID(kube.KindService, "shop", name), t0, nil)
		}
		cm := inventory.CoreID(kube.KindConfigMap, "shop", "gw")
		put(m, cm, t0, map[string]inventory.Value{
			kube.AttrConfigMisroutes: inventory.Text(route)})
		pod := inventory.CoreID(kube.KindPod, "shop", "gw-1")
		put(m, pod, t0, map[string]inventory.Value{
			kube.AttrPhase:      inventory.Text("Running"),
			kube.AttrAddressEnv: inventory.Text("FOOD_HOST"),
			kube.AttrCreated:    inventory.Time(t0.Add(-6 * time.Minute))})
		link(m, pod, inventory.References, cm)

		got := ""
		for _, f := range (ServiceAddress{}).Detect(
			testDetectorContext(m, t0), entityOf(m, pod)) {
			got = f.Summary
		}
		assert.Equal(t, want, got, route)
	}
}

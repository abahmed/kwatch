package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// toolRoute is a custom resource of a tool's route kind.
func toolRoute(
	m *inventory.Model, group string, kind inventory.Kind,
) inventory.EntityID {
	id := inventory.NewEntityID(group, kind, "shop", "web")
	put(m, id, t0, map[string]inventory.Value{
		kube.AttrCustom: inventory.Bool(true)})
	return id
}

// A tool's route to a Service that does not exist is reported at once,
// like a Gateway API route, whatever tool the route is of.
func TestCustomReportsToolRouteBackendMissing(t *testing.T) {
	for _, tt := range []struct {
		name  string
		group string
		kind  inventory.Kind
		want  bool
	}{
		{"ingress route", "traefik.io", "ingressroute", true},
		{"legacy ingress route", "traefik.containo.us",
			"ingressroute", true},
		{"tcp route", "traefik.io", "ingressroutetcp", true},
		{"a kind that routes nothing", "traefik.io", "middleware", false},
		{"the kind of another group", "example.com", "ingressroute",
			false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel()
			route := toolRoute(m, tt.group, tt.kind)
			link(m, route, inventory.RoutesTo,
				newID(kube.KindService, "shop", "service-a"))

			eval := evaluateAfterGrace(Custom{}, m, t0,
				DefaultBackendGrace, route, nil)

			if !tt.want {
				assert.Empty(t, eval.Findings)
				return
			}
			require.Len(t, eval.Findings, 1)
			assert.Equal(t, reasons.IngressBackendNotFound,
				eval.Findings[0].Reason)
			assert.Equal(t, detection.Critical, eval.Findings[0].Severity)
			assert.Contains(t, eval.Findings[0].Summary, "service-a")
		})
	}
}

func TestToolRouteWithItsBackendIsQuiet(t *testing.T) {
	m := newTestModel()
	route := toolRoute(m, "traefik.io", "ingressroute")
	service := newID(kube.KindService, "shop", "service-a")
	put(m, service, t0, nil)
	link(m, route, inventory.RoutesTo, service)

	eval := evaluateAfterGrace(Custom{}, m, t0, DefaultBackendGrace,
		route, nil)

	assert.Empty(t, eval.Findings)
}

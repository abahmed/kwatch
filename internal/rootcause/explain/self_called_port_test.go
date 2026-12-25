package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// callsPort crashes a workload whose calls to the Service orders, which
// has port 8080, are refused on port.
func callsPort(f *fixture, port string) (service, failed inventory.EntityID) {
	service = inventory.CoreID(kube.KindService, "shop", "orders")
	f.observe(service, map[string]inventory.Value{
		kube.AttrSelector:  inventory.Text("app=orders"),
		kube.AttrClusterIP: inventory.Text("10.96.40.7"),
		kube.AttrPorts:     inventory.Text("8080/TCP->8080"),
	})
	pod := f.workload("shop", "api", 1)[0]
	f.fail(containerOf(pod), "CrashLoop", failingH, 2, "dial tcp "+
		"10.96.40.7:"+port+": connect: connection refused")
	return service, containerOf(pod)
}

func TestCalledPortIsBlamedOnlyWhenTheServiceLacksIt(t *testing.T) {
	for _, tc := range []struct {
		name, port string
		edited     bool
		want       bool
	}{
		{"a port the Service does not have", "5050", false, true},
		{"a port it has", "8080", false, false},
		{"the Service was edited", "5050", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			service, _ := callsPort(f, tc.port)
			if tc.edited {
				f.change(service, 1)
			}
			got := false
			for _, area := range f.explain().Areas {
				for _, c := range area.Causes {
					got = got || c.Row == RuleCallsUnservedPort
				}
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

// TestAFrontEndRepeatingACallIsNotBlamedForIt: both logs hold the same
// error, and only cart's settings hold the address.
func TestAFrontEndRepeatingACallIsNotBlamedForIt(t *testing.T) {
	f := newFixture(t)
	redisFixture(f, 1, 1)
	serviceAttrs(f, map[string]inventory.Value{
		kube.AttrPorts: inventory.Text("6379/TCP->6379")})
	line := "Last Exception: UnableToConnect on redis:6380/Interactive"
	cart := loggingCaller(f, "cart", line)
	loggingCaller(f, "front", "could not get the cart: "+line)
	f.attrs(inventory.CoreID(kube.KindPod, "shop", "cart-1-0"),
		map[string]inventory.Value{kube.AttrServiceCalls: inventory.Text(
			"shop/redis:6380")})
	var blamed []string
	for _, area := range f.explain().Areas {
		for _, c := range area.Causes {
			if c.Row == RuleCallsUnservedPort {
				blamed = append(blamed, c.Root.String())
			}
		}
	}
	assert.Equal(t, []string{cart.String()}, blamed)
}

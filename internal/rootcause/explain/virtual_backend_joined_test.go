package explain

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func init() {
	pseudoModes = append(pseudoModes, ModeBackendJoined)
}

// joinedRowCases are callers refused by a new workload that the Service
// they call selects too.
var joinedRowCases = []rowCase{
	{row: RuleCalledServiceJoined, want: "deployment/shop/admin",
		build: func(f *fixture) inventory.EntityID {
			api, _, _ := joinedFixture(f)
			return containerOf(api[0])
		}},
}

// joinedFixture is redis with a second workload, admin, created behind
// its Service a minute before callers are refused.
func joinedFixture(
	f *fixture,
) (api, admin []inventory.EntityID, service inventory.EntityID) {
	service, api, _ = redisFixture(f, 1, 2)
	f.observe(service, map[string]inventory.Value{
		kube.AttrPorts: inventory.Text("6379/TCP->6379")})
	admin = f.workload("shop", "admin", 1)
	f.links[service] = append(f.links[service],
		Link{Type: inventory.Selects, To: admin[0]})
	f.change(inventory.CoreID(kube.KindDeployment, "shop", "admin"), 0)
	failAPI(f, api, refusedRedis)
	return api, admin, service
}

func TestNewWorkloadBehindAServiceIsNotBlamed(t *testing.T) {
	redis := inventory.CoreID(kube.KindDeployment, "shop", "redis")
	for name, alter := range map[string]func(
		f *fixture, api, admin []inventory.EntityID){
		"it declares the called port": func(
			f *fixture, _, admin []inventory.EntityID) {
			f.observe(containerOf(admin[0]), map[string]inventory.Value{
				kube.AttrContainerPorts: inventory.Text("6379")})
		},
		"the older workload changed too": func(
			f *fixture, _, _ []inventory.EntityID) {
			f.change(redis, 1, "spec.template")
		},
		"the calls time out": func(
			f *fixture, api, _ []inventory.EntityID) {
			for _, pod := range api {
				delete(f.findings, containerOf(pod))
			}
			failAPI(f, api, "dial tcp redis:6379: i/o timeout")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			api, admin, _ := joinedFixture(f)
			alter(f, api, admin)

			c, ok := f.explain().CauseOf(containerOf(api[0]))

			if ok && c.Row == RuleCalledServiceJoined {
				t.Fatalf("blamed %s", c.Root)
			}
		})
	}
}

func TestCannotConnectMayBeARefusalButATimeoutIsNot(t *testing.T) {
	for line, want := range map[string]bool{
		"error: cannot connect to db:8080":                     true,
		"error: cannot connect to db:8080: i/o timeout":        false,
		"error: cannot connect to db:8080: no route to host":   false,
		"error: cannot connect to db:8080: Connection refused": true,
	} {
		call := clusterCall{line: line,
			class: endpointClass(strings.ToLower(line))}
		if got := mayBeRefused(call); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
}

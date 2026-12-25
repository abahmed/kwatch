package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ownResolverPod crashes a workload whose pods look names up as resolver
// says, with the error line; the namespace has a Service db.
func ownResolverPod(
	f *fixture, resolver, line string,
) inventory.EntityID {
	f.observe(inventory.CoreID(kube.KindService, "shop", "db"),
		map[string]inventory.Value{kube.AttrSelector: inventory.Text("app=db")})
	own := inventory.CoreID(kube.KindService, "shop", "api")
	f.observe(own, map[string]inventory.Value{
		kube.AttrSelector: inventory.Text("app=api")})
	pod := f.workload("shop", "api", 1)[0]
	f.relate(own, inventory.Selects, pod)
	if resolver != "" {
		f.observe(pod, map[string]inventory.Value{
			kube.AttrOwnResolver: inventory.Text(resolver)})
	}
	f.fail(containerOf(pod), "CrashLoop", failingH, 2,
		line)
	return containerOf(pod)
}

func TestOwnResolverNeedsTheSettingAndAnExistingService(t *testing.T) {
	for _, tc := range []struct {
		name, resolver, host string
		want                 bool
	}{
		{"does not ask the cluster DNS", "dnsPolicy Default", "db", true},
		{"asks the cluster DNS", "", "db", false},
		{"the name is no Service", "dnsPolicy Default", "dbb", false},
		{"its own Service is named too", "dnsPolicy Default",
			"db (caller api)", true},
		{"only its own Service is named", "dnsPolicy Default",
			"dbb (caller api)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			ownResolverPod(f, tc.resolver,
				"java.net.UnknownHostException: "+tc.host)
			got := false
			for _, area := range f.explain().Areas {
				for _, c := range area.Causes {
					got = got || c.Row == RuleOwnResolver
				}
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

// A client that names nothing is blamed on the resolver only when the pod
// has DNS servers of its own that no Ready pod uses.
func TestOwnResolverOfAClientThatNamesNothing(t *testing.T) {
	const servers = "dnsPolicy None, nameservers 10.9.9.9"
	const lost = "NacosException: Client not connected, status:STARTING"
	for _, tc := range []struct {
		name, resolver, line string
		neighbour, want      bool
	}{
		{"alone with its servers", servers, lost, false, true},
		{"a Ready pod uses them too", servers, lost, true, false},
		{"the usual node resolver", "dnsPolicy Default", lost, false, false},
		{"asks the cluster DNS", "", lost, false, false},
		{"the address was found", servers,
			"dial tcp 10.0.0.7:5432: connect: connection refused",
			false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.neighbour {
				f.observe(f.workload("shop", "web", 1)[0],
					map[string]inventory.Value{
						kube.AttrReady:       inventory.Bool(true),
						kube.AttrOwnResolver: inventory.Text(servers)})
			}
			ownResolverPod(f, tc.resolver, tc.line)
			got := false
			for _, area := range f.explain().Areas {
				for _, c := range area.Causes {
					got = got || c.Row == RuleOwnResolver
				}
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

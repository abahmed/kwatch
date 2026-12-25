package explain

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const timedOut = "error: dial tcp %s:443: i/o timeout"

// loggingCaller is a Ready workload whose log says since minute 60 that
// its calls fail with text; its pod has run for an hour before that.
func loggingCaller(f *fixture, name, text string) inventory.EntityID {
	f.now = t0.Add(65 * time.Minute)
	for _, pod := range f.workload("shop", name, 1) {
		f.attrs(pod, map[string]inventory.Value{
			kube.AttrCreated: inventory.Time(t0)})
	}
	id := inventory.CoreID(kube.KindDeployment, "shop", name)
	f.fail(id, detection.ModeLogCallFailing, degradedH, 60, text)
	return id
}

// outsideCallers log that calls to as many different hosts time out.
func outsideCallers(f *fixture, n int) []inventory.EntityID {
	var out []inventory.EntityID
	for i := range n {
		out = append(out, loggingCaller(f, fmt.Sprintf("app%d", i),
			fmt.Sprintf(timedOut, fmt.Sprintf("api.host%d.example", i))))
	}
	return out
}

var outsideRowCases = []rowCase{
	{row: RuleExternalEndpointStopped,
		want: "external-endpoint//db.example.com:443",
		build: func(f *fixture) inventory.EntityID {
			return loggingCaller(f, "api",
				fmt.Sprintf(timedOut, "db.example.com"))
		}},
	{row: RuleClusterEgressDown, want: ClusterEgress.String(),
		build: func(f *fixture) inventory.EntityID {
			return outsideCallers(f, egressHosts)[0]
		}},
	{row: RuleCalledServiceRejects, want: "deployment/shop/redis",
		build: func(f *fixture) inventory.EntityID {
			_, _, cache := redisFixture(f, 1, 1)
			f.ready(cache...)
			f.change(inventory.CoreID(kube.KindDeployment, "shop",
				"redis"), 58, "spec.template.spec.containers[app].args")
			return loggingCaller(f, "front", "redis://redis:6379: "+
				"NOAUTH Authentication required")
		}},
}

func TestTheOnlyCallerIsDoubtedAfterItsOwnChange(t *testing.T) {
	f := newFixture(t)
	id := loggingCaller(f, "api", fmt.Sprintf(timedOut, "db.example.com"))
	f.change(id, 58, "spec.template.spec.containers[app].env[DB]")

	c, ok := f.explain().CauseOf(id)

	assert.False(t, ok && c.Root.Kind == KindExternalEndpoint, c.Root)
}

func TestEgressIsNotBlamedWhenAHostAnswers(t *testing.T) {
	f := newFixture(t)
	callers := outsideCallers(f, egressHosts)
	loggingCaller(f, "refused", "error: dial tcp api.other.example:443: "+
		"connect: connection refused")

	c, ok := f.explain().CauseOf(callers[0])

	assert.False(t, ok && c.Root == ClusterEgress)
}

func TestSiteOfCountsHostsOfOneProviderOnce(t *testing.T) {
	assert.Equal(t, siteOf("eu.api.example.com"), siteOf("us.example.com"))
	assert.Equal(t, "203.0.113.7", siteOf("203.0.113.7"))
}

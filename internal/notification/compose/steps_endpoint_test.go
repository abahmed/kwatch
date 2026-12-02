package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

func endpointIncident(name string) incident.Incident {
	return incident.Incident{
		Root: inventory.CoreID(kube.KindDeployment, "shop", "api"),
		Cause: &rootcause.CauseRecord{Root: inventory.CoreID(
			explain.KindExternalEndpoint, "", name), Score: 0.8},
	}
}

// A cause that is an endpoint outside the cluster gets its own checks,
// built from the real host and port: a connection test from a one-off
// pod in the workload's namespace (a check, said to start a pod), the
// endpoint's own status and the namespace's NetworkPolicies.
func TestEndpointStepsUseTheRealHostAndPort(t *testing.T) {
	got := endpointSteps(endpointIncident("db.example.com:5432"))
	assert.Equal(t, []notification.Step{
		{Text: "Test whether db.example.com:5432 answers from shop " +
			"(a one-off pod, removed when it ends)",
			Command: "kubectl run endpoint-check --rm -i " +
				"--restart=Never --image=busybox:1.36 -n shop -- " +
				"nc -zv -w 5 db.example.com 5432"},
		{Text: "Check db.example.com's own status where it runs: " +
			"kwatch only sees it from the cluster"},
		{Text: "See whether a NetworkPolicy in shop limits egress to " +
			"db.example.com:5432",
			Command: "kubectl get networkpolicy -n shop"},
	}, got)
	// They follow the steps for the failing workload.
	all := causeSteps(endpointIncident("db.example.com:5432"), nil)
	assert.Equal(t, got, all[len(all)-len(got):])
}

// Without a port, a quoted shell word or another kind of cause there
// are none: nothing is guessed.
func TestEndpointStepsOnlyForAHostAndPort(t *testing.T) {
	assert.Nil(t, endpointSteps(endpointIncident("db.example.com")))
	assert.Nil(t, endpointSteps(endpointIncident(":5432")))
	assert.Nil(t, endpointSteps(incident.Incident{}))
	p := endpointIncident("db.example.com:5432")
	p.Cause.Root = inventory.CoreID(kube.KindService, "shop", "db")
	assert.Nil(t, endpointSteps(p))
	// A host that is not a plain shell word is quoted.
	odd := endpointSteps(endpointIncident("db;rm:5432"))
	assert.Contains(t, odd[0].Command, "nc -zv -w 5 'db;rm' 5432")
}

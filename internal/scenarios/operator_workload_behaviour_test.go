package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
)

// incidentRooted is the tracked incident with root, if any.
func incidentRooted(
	incidents []incident.Incident, root string,
) (incident.Incident, bool) {
	for _, p := range incidents {
		if p.Root.String() == root {
			return p, true
		}
	}
	return incident.Incident{}, false
}

// memberOf reports whether p holds a finding of entity.
func memberOf(p incident.Incident, entity string) bool {
	for key := range p.Members {
		if key.Entity.String() == entity {
			return true
		}
	}
	return false
}

// The one Deployment of an older Kyverno install runs every controller,
// so it is the controller of the ClusterPolicies: their unobserved edits
// are told with its crash, not as problems of their own (before: the
// project's admission-controller part was looked for, none was found,
// and each policy opened an incident of its own).
func TestKyvernoSingleDeploymentControlsThePolicies(t *testing.T) {
	result := replayNamed(t, "kyverno-single-deployment-down-policies-stuck")

	p, ok := incidentRooted(result.Incidents, "deployment/kyverno/kyverno")
	require.True(t, ok, "the Deployment's crash is an incident")
	for _, policy := range []string{
		"clusterpolicy.kyverno.io//require-team",
		"clusterpolicy.kyverno.io//disallow-latest",
	} {
		assert.True(t, memberOf(p, policy), policy)
		_, alone := incidentRooted(result.Incidents, policy)
		assert.False(t, alone, policy)
	}
}

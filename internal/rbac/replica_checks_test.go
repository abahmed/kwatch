package rbac

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// names groups the checks by "resource verb" into the names checked.
func names(checks []kube.Access) map[string][]string {
	out := map[string][]string{}
	for _, c := range checks {
		key := c.Resource.Group + "/" + c.Resource.Name + " " + c.Verb
		out[key] = append(out[key], c.Name)
	}
	return out
}

func TestReplicaChecksNameEveryOrdinal(t *testing.T) {
	checks := ReplicaChecks("ops", "kw", true)
	got := names(checks)
	assert.Equal(t, []string{"kw"}, got["apps/statefulsets get"])
	assert.Len(t, got["/pods patch"], ReplicaOrdinals)
	assert.Len(t, got["/pods delete"], ReplicaOrdinals)
	assert.Len(t, got["/persistentvolumeclaims delete"], ReplicaOrdinals)
	assert.Equal(t, "kw-0", got["/pods patch"][0])
	assert.Equal(t, "kw-9", got["/pods delete"][ReplicaOrdinals-1])
	assert.Equal(t, "data-kw-9",
		got["/persistentvolumeclaims delete"][ReplicaOrdinals-1])
	for _, c := range checks {
		assert.Equal(t, "ops", c.Namespace, "own namespace only")
		assert.NotEmpty(t, c.Name, "every check is by name")
		assert.False(t, c.Required, "the replica duties are optional")
	}
}

func TestReplicaChecksLeaveDeletesOutWithoutRepairs(t *testing.T) {
	got := names(ReplicaChecks("kwatch", "kwatch", false))
	assert.Empty(t, got["/pods delete"])
	assert.Empty(t, got["/persistentvolumeclaims delete"])
	assert.Len(t, got["/pods patch"], ReplicaOrdinals)
}

// A refused replica permission is optional: it never reads as a
// required one missing.
func TestReplicaChecksRefusedAreOptional(t *testing.T) {
	m := NewMonitor(reviewer(map[string]bool{"pods": true,
		"persistentvolumeclaims": true, "statefulsets": true}, nil),
		ReplicaChecks("kwatch", "kwatch", true), clock.RealClock{},
		func(Status) {})
	status := m.Sweep(context.Background())
	assert.Len(t, status.Missing, 1+3*ReplicaOrdinals)
	assert.False(t, status.RequiredMissing())
}

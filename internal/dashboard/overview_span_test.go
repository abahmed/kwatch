package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

// The tile names one namespace, counts several, and says nothing when
// an issue belongs to none.
func TestOverviewSpan(t *testing.T) {
	a, b := testIncident("a", "demo", 0), testIncident("b", "shop", 0)
	b.State = incident.Open
	a.State, a.Tier, b.Tier = incident.Open, incident.Notify, incident.Page
	n, name := spanOf([]incident.Incident{a, a})
	assert.Equal(t, 1, n)
	assert.Equal(t, "demo", name)
	n, name = spanOf([]incident.Incident{a, b})
	assert.Equal(t, 2, n)
	assert.Empty(t, name)
	b.Root.Namespace = ""
	n, _ = spanOf([]incident.Incident{a, b})
	assert.Zero(t, n)
}

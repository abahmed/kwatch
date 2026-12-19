package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
)

// The daily count of a page's returns is a digest line: it never makes
// the digest a page, and still reaches the providers of its incident
// (its owner, namespace and reasons) at the digest's severity.
func TestComingBackLineNeverRaisesTheDigest(t *testing.T) {
	p := ownedPod("search")
	p.Tier = incident.Page
	line := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonStillReturning}

	msg := Writer{}.Digest([]incident.Decision{line}, nil, nil, writerNow)

	assert.Equal(t, "info", msg.Route.Severity)
	assert.False(t, msg.IsPage())
	require.Len(t, msg.Route.AnyOf, 1)
	alt := msg.Route.AnyOf[0]
	assert.Equal(t, "info", alt.Severity)
	assert.Equal(t, []string{"search"}, alt.Owners)
	assert.NotEmpty(t, alt.Namespaces)
	assert.NotEmpty(t, alt.Reasons)
}

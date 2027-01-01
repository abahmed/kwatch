package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The root's own failure that left with a revised cause is explained
// by the root it went to, until it fails here again.
func TestExplainedElsewhereNamesWhereTheRootsFailureWent(t *testing.T) {
	r, _ := pagedCaller(t)
	stuck := sig(r.deploy, reasons.ProgressDeadlineExceeded,
		detection.Warning)
	assert.Empty(t, r.of(r.deploy).ExplainedElsewhere())

	builder := entity(kube.KindDeployment, "builder")
	r.cause(r.deploy, builder, "builder has no ready pod")
	r.raise(at(3*time.Minute), stuck)
	require.Contains(t, r.of(builder).Members, stuck.Key())
	assert.Equal(t, "deployment shop/builder",
		r.of(r.deploy).ExplainedElsewhere())

	delete(r.rule.causes, r.deploy)
	r.clear(at(4*time.Minute), stuck)
	r.raise(at(5*time.Minute), stuck)
	require.Contains(t, r.of(r.deploy).Members, stuck.Key())
	assert.Empty(t, r.of(r.deploy).ExplainedElsewhere())
}

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/config"
)

func testBuild(t *testing.T, cfg *config.Config) *pipelineBuild {
	t.Helper()
	p, err := newPipelineBuild(pipelineDeps(t, cfg), openTestStore(t))
	require.NoError(t, err)
	t.Cleanup(p.close)
	return p
}

// The configuration reaches the parts that act on it, with no key in
// sight: the license decides only whether kwatch runs.
func TestPipelineBuildRunsEveryPart(t *testing.T) {
	p := testBuild(t, &config.Config{
		SeverityByReason: map[string]string{"OOMKilled": "critical"},
		Runbooks:         map[string]string{"OOMKilled": "https://wiki/oom"},
	})
	assert.NotNil(t, p.flight)
	assert.NotNil(t, p.newInvestigator())
	assert.Len(t, p.newWriter().Runbooks, 1)
	assert.Equal(t, "critical",
		p.incidentConfig().SeverityByReason["OOMKilled"])
}

package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The failure that goes on after the nodes start is its own incident:
// the wait that every pod shared does not move to it, so it carries no
// member, no timeline entry and no moved-in incident of namespace dev.
func TestNodeStartKeepsOtherNamespaceOut(t *testing.T) {
	result := replayNamed(t, "node-start-unrelated-stuck")
	found := false
	for _, p := range result.Incidents {
		if p.Root.Namespace != "secrets" {
			continue
		}
		found = true
		for key := range p.Members {
			assert.NotEqual(t, "dev", key.Entity.Namespace, key.Entity)
		}
		for _, e := range p.Timeline {
			if e.Entity != nil {
				assert.NotEqual(t, "dev", e.Entity.Namespace, e.Text)
			}
		}
		assert.Empty(t, p.Moved.From, pageTexts(result))
	}
	require.True(t, found, pageTexts(result))
}

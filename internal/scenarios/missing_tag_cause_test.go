package scenarios

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
)

// namePrefix is a kubectl target cut at a dash: "pods web-builder-".
var namePrefix = regexp.MustCompile(`\S-(\s|$)`)

// The builder whose own pod pulls a tag the registry does not have is
// the root, its first message says which image is missing, the caller
// is explained by it, and its step describes a pod that exists.
func TestMissingTagBuilderIsStatedAsTheCause(t *testing.T) {
	t.Parallel()
	_, _, result := replayScenario(t, labelledDir,
		"init-fetch-from-missing-tag-backend")
	require.NotEmpty(t, result.Messages)
	first, p := result.Messages[0], result.Decisions[0].Incident

	assert.Equal(t, "deployment/shop/web-builder", p.Root.String())
	text := notification.Text(first)
	assert.Contains(t, text, "Image "+missingTagImage+" does not exist: "+
		"registry.example.com answers")
	assert.Contains(t, text, "Both failing apps use it.")
	callers := 0
	for key := range p.Members {
		if strings.HasPrefix(key.Entity.Name, "web-") &&
			!strings.HasPrefix(key.Entity.Name, "web-builder-") {
			callers++
		}
	}
	assert.Positive(t, callers, "the caller's failures join the builder")

	var described string
	for _, s := range first.Steps {
		assert.False(t, namePrefix.MatchString(s.Command),
			"step names a cut name: %q", s.Command)
		if rest, ok := strings.CutPrefix(s.Command,
			"kubectl describe pod "); ok {
			described, _, _ = strings.Cut(rest, " ")
		}
	}
	require.NotEmpty(t, described, "no step describes the pod")
	own := kube.ContainerID("shop", described, "app")
	known := false
	for key := range p.Members {
		known = known || key.Entity == own
	}
	assert.True(t, known, "the described pod %q is the builder's",
		described)
}

package dashboard

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The suggested silence matches the pods Kubernetes names after the
// workload and not those of another workload whose name starts the
// same way.
func TestNoisySilenceMatchesOnlyTheWorkloadsOwnPods(t *testing.T) {
	cases := []struct {
		kind      inventory.Kind
		own, peer string
	}{
		{kube.KindDeployment, "app-a-7d9f8c6b5-x2k9q",
			"app-a-worker-7d9f8c6b5-x2k9q"},
		{kube.KindStatefulSet, "app-a-0", "app-a-worker-0"},
		{kube.KindDaemonSet, "app-a-x2k9q", "app-a-worker-x2k9q"},
		{kube.KindJob, "app-a-x2k9q", "app-a-worker-x2k9q"},
		{kube.KindCronJob, "app-a-29400000-x2k9q",
			"app-a-worker-29400000-x2k9q"},
	}
	for _, c := range cases {
		root := inventory.EntityID{Kind: c.kind, Namespace: "prod",
			Name: "app-a"}
		pattern := silencePattern(t, silenceSetting(root, "OOMKilled"))
		assert.True(t, pattern.MatchString(c.own), "%s %s", c.kind, c.own)
		assert.False(t, pattern.MatchString(c.peer), "%s %s", c.kind,
			c.peer)
	}
}

func silencePattern(t *testing.T, setting string) *regexp.Regexp {
	t.Helper()
	m := regexp.MustCompile(`podNamePatterns: \["(.*)"\]`).
		FindStringSubmatch(setting)
	require.Len(t, m, 2, setting)
	return regexp.MustCompile(m[1])
}

package kube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

const (
	repoA  = "https://github.com/example/deploy"
	repoB  = "https://github.com/example/other"
	midSHA = "2222222222222222222222222222222222222222"
)

// deploysModel holds the Argo CD application argocd/shop with the given
// AttrDeploys lines, newest first.
func deploysModel(t *testing.T, lines ...string) *inventory.Model {
	t.Helper()
	m := inventory.NewModel(inventory.Options{})
	id := inventory.NewEntityID("argoproj.io", "application", "argocd",
		"shop")
	_, err := m.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: ObservationSource, At: fixedAt(), Entity: id,
		Attributes: map[string]inventory.Value{AttrDeploys: inventory.Text(
			strings.Join(lines, "\n"))}})
	require.NoError(t, err)
	return m
}

func deployLineOf(start, end, revision, repo string) string {
	return "2026-12-14T" + start + "Z|2026-12-14T" + end + "Z|" + revision +
		"|" + repo
}

func TestPreviousRevisionIsTheDeployBeforeTheChanges(t *testing.T) {
	newest := deployLineOf("12:23:25", "12:23:27", newCommit, repoA)
	tests := []struct {
		name  string
		lines []string
		clock string
		want  string
	}{
		{"older deploy of another revision",
			[]string{newest, deployLineOf("09:00:00", "09:00:02",
				oldCommit, repoA)}, "12:23:26", oldCommit},
		{"redeploy of the same revision is skipped",
			[]string{newest, deployLineOf("11:00:00", "11:00:02",
				newCommit, repoA), deployLineOf("09:00:00", "09:00:02",
				oldCommit, repoA)}, "12:23:26", oldCommit},
		{"older deploy without a repository",
			[]string{newest, deployLineOf("09:00:00", "09:00:02",
				midSHA, "")}, "12:23:26", midSHA},
		{"older deploy from another repository",
			[]string{newest, deployLineOf("09:00:00", "09:00:02",
				oldCommit, repoB)}, "12:23:26", ""},
		{"first deploy recorded", []string{newest}, "12:23:26", ""},
		{"change that is no deploy's", []string{newest, deployLineOf(
			"09:00:00", "09:00:02", oldCommit, repoA)}, "11:00:00", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := deploysModel(t, tt.lines...)
			got, ok := PreviousRevision(m, "argocd/shop", argoWriter,
				at(tt.clock))
			assert.Equal(t, tt.want != "", ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPreviousRevisionNeedsTheToolsWriter(t *testing.T) {
	m := deploysModel(t,
		deployLineOf("12:23:25", "12:23:27", newCommit, repoA),
		deployLineOf("09:00:00", "09:00:02", oldCommit, repoA))
	_, ok := PreviousRevision(m, "argocd/shop", "kubectl-rollout",
		at("12:23:26"))
	assert.False(t, ok)
}

package kube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

const (
	argoWriter = "argocd-controller"
	oldCommit  = "1111111111111111111111111111111111111111"
	newCommit  = "952c55bb1b7db977d6de38b08974e83d07b27174"
)

func historyEntry(started, finished, revision string) map[string]any {
	return map[string]any{"deployStartedAt": started,
		"deployedAt": finished, "revision": revision,
		"source": map[string]any{
			"repoURL": "git@github.com:example/deploy.git"}}
}

// application is an Argo CD Application in namespace ns whose history
// holds an older deploy and one from 12:23:25 to 12:23:27.
func application(ns string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "argoproj.io/v1alpha1", "kind": "Application",
		"metadata": map[string]any{"name": "shop", "namespace": ns},
		"status": map[string]any{"history": []any{
			historyEntry("2026-12-14T09:00:00Z", "2026-12-14T09:00:02Z",
				oldCommit),
			historyEntry("2026-12-14T12:23:25Z", "2026-12-14T12:23:27Z",
				newCommit),
			historyEntry("", "not a time", "main"),
		}},
	}}
}

func deployModel(t *testing.T, ns string) *inventory.Model {
	t.Helper()
	d, ok := NewUnstructuredSchema("argoproj.io", "Application").
		Describe(application(ns))
	require.True(t, ok)
	m := inventory.NewModel(inventory.Options{})
	_, err := m.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: ObservationSource, At: fixedAt(), Entity: d.ID,
		Attributes: d.Attributes})
	require.NoError(t, err)
	return m
}

func fixedAt() time.Time {
	return time.Date(2026, 12, 14, 13, 0, 0, 0, time.UTC)
}

func at(clock string) time.Time {
	t, _ := time.Parse(time.RFC3339, "2026-12-14T"+clock+"Z")
	return t
}

func TestApplicationRecordsItsDeploysNewestFirst(t *testing.T) {
	d, ok := NewUnstructuredSchema("argoproj.io", "Application").
		Describe(application("argocd"))
	require.True(t, ok)
	assert.Equal(t,
		"2026-12-14T12:23:25Z|2026-12-14T12:23:27Z|"+newCommit+
			"|https://github.com/example/deploy\n"+
			"2026-12-14T09:00:00Z|2026-12-14T09:00:02Z|"+oldCommit+
			"|https://github.com/example/deploy",
		d.Attributes[AttrDeploys].AsText())
}

// A change made while a deploy ran came from its revision; one made
// between deploys came from none of them.
func TestDeployedRevisionMatchesTheDeployAtTheChange(t *testing.T) {
	m := deployModel(t, "argocd")
	repo, revision, ok := DeployedRevision(m, "argocd/shop", argoWriter,
		at("12:23:26"))
	assert.True(t, ok)
	assert.Equal(t, newCommit, revision)
	assert.Equal(t, "https://github.com/example/deploy", repo)

	_, _, ok = DeployedRevision(m, "argocd/shop", argoWriter, at("11:00:00"))
	assert.False(t, ok, "between deploys")
	_, _, ok = DeployedRevision(m, "argocd/other", argoWriter, at("12:23:26"))
	assert.False(t, ok, "another application")
	_, _, ok = DeployedRevision(m, "flux/shop", argoWriter, at("12:23:26"))
	assert.False(t, ok, "another tool")
	_, _, ok = DeployedRevision(m, "argocd/shop", "kubectl-rollout",
		at("12:23:26"))
	assert.False(t, ok, "another writer during the deploy")
}

// Argo CD names an application outside its own namespace
// "<namespace>_<name>" in the labels it puts on what it deploys.
func TestDeployedRevisionFindsAnApplicationInAnotherNamespace(t *testing.T) {
	m := deployModel(t, "team-a")
	_, revision, ok := DeployedRevision(m, "argocd/team-a_shop",
		argoWriter, at("12:23:27"))
	assert.True(t, ok)
	assert.Equal(t, newCommit, revision)
}

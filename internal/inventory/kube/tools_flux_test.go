package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

const (
	fluxOld = "1111111111111111111111111111111111111111"
	fluxNew = "952c55bb1b7db977d6de38b08974e83d07b27174"
)

// fluxWriter is the field manager the kustomize controller applies as.
const fluxWriter = "kustomize-controller"

func fluxSnapshot(first, revision string) map[string]any {
	return map[string]any{
		"digest":               "sha256:0f",
		"firstReconciled":      first,
		"lastReconciled":       "2026-12-14T13:00:00Z",
		"lastReconciledStatus": "ReconciliationSucceeded",
		"metadata":             map[string]any{"revision": revision},
	}
}

// kustomization is a Flux Kustomization in flux-system whose history
// holds, newest first, the commit applied at 12:23 and the one at 09:00.
func kustomization(
	history []any, source map[string]any,
) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "kustomize.toolkit.fluxcd.io/v1",
		"kind":       "Kustomization",
		"metadata": map[string]any{
			"name": "shop", "namespace": "flux-system"},
		"spec":   map[string]any{"sourceRef": source},
		"status": map[string]any{"history": history},
	}}
}

func gitSource(name string) map[string]any {
	return map[string]any{"kind": "GitRepository", "name": name}
}

func gitRepository(url string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "source.toolkit.fluxcd.io/v1",
		"kind":       "GitRepository",
		"metadata": map[string]any{
			"name": "deploy", "namespace": "flux-system"},
		"spec": map[string]any{"url": url},
	}}
}

func fluxHistory() []any {
	return []any{
		fluxSnapshot("2026-12-14T12:23:27Z", "main@sha1:"+fluxNew),
		fluxSnapshot("2026-12-14T09:00:02Z", "main@sha1:"+fluxOld),
	}
}

func fluxModel(
	t *testing.T, objs ...*unstructured.Unstructured,
) *inventory.Model {
	t.Helper()
	m := inventory.NewModel(inventory.Options{})
	for _, obj := range objs {
		gvk := obj.GroupVersionKind()
		d, ok := NewUnstructuredSchema(gvk.Group, gvk.Kind).Describe(obj)
		require.True(t, ok)
		_, err := m.Apply(inventory.Observation{Kind: inventory.Observed,
			Source: ObservationSource, At: fixedAt(), Entity: d.ID,
			Attributes: d.Attributes})
		require.NoError(t, err)
	}
	return m
}

func describeFlux(t *testing.T, obj *unstructured.Unstructured) string {
	t.Helper()
	gvk := obj.GroupVersionKind()
	d, ok := NewUnstructuredSchema(gvk.Group, gvk.Kind).Describe(obj)
	require.True(t, ok)
	return d.Attributes[AttrDeploys].AsText()
}

func TestKustomizationRecordsItsDeploysNewestFirst(t *testing.T) {
	got := describeFlux(t, kustomization(fluxHistory(),
		gitSource("deploy")))
	assert.Equal(t,
		"2026-12-14T12:21:27Z|2026-12-14T12:23:27Z|"+fluxNew+"|\n"+
			"2026-12-14T08:58:02Z|2026-12-14T09:00:02Z|"+fluxOld+"|",
		got)
}

func TestKustomizationRevisionsAreCommitsOnly(t *testing.T) {
	const digest = "sha256:" +
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	tests := []struct {
		name     string
		revision string
		want     string
	}{
		{"branch and commit", "main@sha1:" + fluxNew, fluxNew},
		{"tag and commit", "v1.4.0@sha1:" + fluxNew, fluxNew},
		{"absolute reference", "refs/tags/v1.4.0@sha1:" + fluxNew,
			fluxNew},
		{"commit alone", "sha1:" + fluxNew, fluxNew},
		{"OCI artifact digest", "latest@" + digest, ""},
		{"a digest alone", digest, ""},
		{"no marker", "main", ""},
		{"marker without commit", "main@sha1:", ""},
		{"not a hash", "main@sha1:not-a-commit", ""},
		{"marker inside a word", "main-sha1:" + fluxNew, ""},
		{"no revision", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := describeFlux(t, kustomization([]any{
				fluxSnapshot("2026-12-14T12:23:27Z", tt.revision)},
				gitSource("deploy")))
			if tt.want == "" {
				assert.Empty(t, got)
				return
			}
			assert.Contains(t, got, "|"+tt.want+"|")
		})
	}
}

func TestKustomizationSkipsUnusableHistory(t *testing.T) {
	history := []any{
		"not an entry",
		map[string]any{"metadata": map[string]any{
			"revision": "main@sha1:" + fluxNew}},
		fluxSnapshot("yesterday", "main@sha1:"+fluxNew),
		fluxSnapshot("2026-12-14T09:00:02Z", "main@sha1:"+fluxOld),
	}
	got := describeFlux(t, kustomization(history, gitSource("deploy")))
	assert.Equal(t,
		"2026-12-14T08:58:02Z|2026-12-14T09:00:02Z|"+fluxOld+"|", got)
	assert.Empty(t, describeFlux(t, kustomization(nil, nil)))
}

// The commit of a deploy comes with the address of the Git source the
// Kustomization names, found when the deploy is looked up.
func TestDeployedRevisionOfFluxFindsTheRepository(t *testing.T) {
	m := fluxModel(t,
		kustomization(fluxHistory(), gitSource("deploy")),
		gitRepository("ssh://git@github.com/example/deploy.git"))

	repo, revision, ok := DeployedRevision(m, "flux/shop", fluxWriter,
		at("12:22:30"))

	require.True(t, ok)
	assert.Equal(t, "https://github.com/example/deploy", repo)
	assert.Equal(t, fluxNew, revision)

	_, revision, ok = DeployedRevision(m, "flux/shop", fluxWriter,
		at("08:59:00"))
	require.True(t, ok)
	assert.Equal(t, fluxOld, revision)
}

func TestDeployedRevisionOfFluxWithoutAKnownRepository(t *testing.T) {
	tests := []struct {
		name string
		objs []*unstructured.Unstructured
	}{
		{"the source is not listed", []*unstructured.Unstructured{
			kustomization(fluxHistory(), gitSource("deploy"))}},
		{"another source", []*unstructured.Unstructured{
			kustomization(fluxHistory(), gitSource("other")),
			gitRepository("https://github.com/example/deploy")}},
		{"an OCI source", []*unstructured.Unstructured{
			kustomization(fluxHistory(), map[string]any{
				"kind": "OCIRepository", "name": "deploy"}),
			gitRepository("https://github.com/example/deploy")}},
		{"a source with credentials", []*unstructured.Unstructured{
			kustomization(fluxHistory(), gitSource("deploy")),
			gitRepository("https://user:token@github.com/example/deploy")}},
		{"a source in another namespace", []*unstructured.Unstructured{
			kustomization(fluxHistory(), map[string]any{
				"kind": "GitRepository", "name": "deploy",
				"namespace": "other"}),
			gitRepository("https://github.com/example/deploy")}},
		{"no source reference", []*unstructured.Unstructured{
			kustomization(fluxHistory(), nil)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := fluxModel(t, tt.objs...)

			repo, revision, ok := DeployedRevision(
				m, "flux/shop", fluxWriter, at("12:22:30"))

			require.True(t, ok)
			assert.Empty(t, repo)
			assert.Equal(t, fluxNew, revision)
		})
	}
}

func TestDeployedRevisionOfFluxOutsideItsDeploys(t *testing.T) {
	m := fluxModel(t, kustomization(fluxHistory(), gitSource("deploy")))
	for name, app := range map[string]string{
		"between deploys":  "flux/shop",
		"another app":      "flux/other",
		"another tool":     "argocd/shop",
		"no name":          "flux/",
		"no tool":          "shop",
		"after the deploy": "flux/shop",
	} {
		clock := "10:30:00"
		if name == "after the deploy" {
			clock = "12:30:00"
		}
		_, _, ok := DeployedRevision(m, app, fluxWriter, at(clock))
		assert.False(t, ok, name)
	}
}

func TestSourcesTellOnlyAnAddressKwatchCanLink(t *testing.T) {
	for url, want := range map[string]string{
		"https://github.com/example/deploy.git": "https://github.com/example/deploy",
		"ssh://git@gitlab.com/example/deploy":   "https://gitlab.com/example/deploy",
		"https://user:token@github.com/example": "",
		"file:///srv/git/deploy":                "",
		"":                                      "",
	} {
		gvk := gitRepository(url).GroupVersionKind()
		d, ok := NewUnstructuredSchema(gvk.Group, gvk.Kind).
			Describe(gitRepository(url))
		require.True(t, ok)
		assert.Equal(t, want, d.Attributes[AttrRepoURL].AsText(), url)
	}
}

package kube

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// A custom resource the default role leaves out is optional; a kind the
// checks read is not, built-in or dynamic.
func TestOptionalKindIsOutsideTheDefaultRole(t *testing.T) {
	for kind, want := range map[string]bool{
		"widgets.example.com":               true,
		"podtemplates":                      true,
		"pods":                              false,
		"secrets":                           false,
		"priorityclasses.scheduling.k8s.io": false,
		"customresourcedefinitions." + crdResource.Group: false,
		"httproutes.gateway.networking.k8s.io":           false,
	} {
		assert.Equal(t, want, optionalKind(kind), kind)
	}
}

// The refused kinds the checks need come first, so the bounded list
// keeps them, and the optional ones are counted, the unlisted included.
func TestBuildCoverageListsNeededKindsFirstAndCountsOptional(t *testing.T) {
	got := BuildCoverage(CoverageInput{
		Unavailable: []SourceStatus{{Resource: "pods",
			Reason: ReasonPermissionDenied, Required: true}},
		Dynamic: DynamicStatus{OptionalDenied: 178, Kinds: []DynamicKind{
			{Resource: "accesspolicies.example.com",
				Reason: ReasonPermissionDenied},
			{Resource: "priorityclasses.scheduling.k8s.io",
				Reason: ReasonPermissionDenied},
		}},
	})
	require.Len(t, got.Kinds.Unreadable, 3)
	assert.Equal(t, "pods", got.Kinds.Unreadable[0].Kind)
	assert.Equal(t, "priorityclasses.scheduling.k8s.io",
		got.Kinds.Unreadable[1].Kind)
	assert.False(t, got.Kinds.Unreadable[1].Optional)
	assert.True(t, got.Kinds.Unreadable[2].Optional)
	assert.Equal(t, 178, got.Kinds.Optional)
}

// The dynamic status counts every optional refusal, also the ones its
// bounded list leaves out.
func TestOptionalDeniedCountsEveryOptionalRefusal(t *testing.T) {
	kinds := []DynamicKind{
		dynamicKind("widgets.example.com", ReasonPermissionDenied),
		dynamicKind("gadgets.example.com", ReasonPermissionDenied),
		dynamicKind("gizmos.example.com", ReasonWatchBudget),
		dynamicKind("priorityclasses.scheduling.k8s.io",
			ReasonPermissionDenied),
	}
	assert.Equal(t, 2, optionalDenied(kinds))
	assert.False(t, kinds[2].Optional, "only a refusal is optional")
}

// The bounded status list keeps a refused kind the checks need, however
// many optional ones sort before it by name.
func TestDynamicStatusListKeepsNeededKinds(t *testing.T) {
	var kinds []DynamicKind
	for i := 0; i < MaxDynamicStatusKinds+5; i++ {
		kinds = append(kinds, dynamicKind(
			fmt.Sprintf("a%02d.example.com", i), ReasonPermissionDenied))
	}
	needed := "httproutes.gateway.networking.k8s.io"
	kinds = append(kinds, dynamicKind(needed, ReasonPermissionDenied))

	got, truncated := boundDynamicKinds(kinds)

	require.True(t, truncated)
	require.Len(t, got, MaxDynamicStatusKinds)
	assert.Equal(t, needed, got[0].Resource)
	assert.False(t, got[0].Optional)
	assert.True(t, got[1].Optional)
}

// A kind named like a credential is watched for metadata only, so the
// API server never sends kwatch its contents; references such as an
// ExternalSecret keep their status watch.
func TestCredentialKindsAreWatchedForMetadataOnly(t *testing.T) {
	typed := typedResources()
	for _, tc := range []struct {
		gvr  schema.GroupVersionResource
		want WatchMode
	}{
		{schema.GroupVersionResource{Group: "example.com", Version: "v1",
			Resource: "authcodes"}, WatchMetadata},
		{schema.GroupVersionResource{Group: "example.com", Version: "v1",
			Resource: "refreshtokens"}, WatchMetadata},
		{schema.GroupVersionResource{Group: "example.io", Version: "v1",
			Resource: "registryaccesstokens"}, WatchMetadata},
		{schema.GroupVersionResource{Group: "example.com", Version: "v1",
			Resource: "passwords"}, WatchMetadata},
		{schema.GroupVersionResource{Group: "example.io", Version: "v1",
			Resource: "externalsecrets"}, WatchStatus},
		{schema.GroupVersionResource{Group: "example.com", Version: "v1",
			Resource: "widgets"}, WatchStatus},
	} {
		p, ok := planResource(tc.gvr, "Kind", true, typed)
		require.True(t, ok, tc.gvr.String())
		assert.Equal(t, tc.want, p.mode, tc.gvr.Resource)
	}
}

package kube

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func gvrOf(resource string) schema.GroupVersionResource {
	return schema.GroupVersionResource{
		Group: "example.com", Version: "v1", Resource: resource,
	}
}

func TestDynamicSourceSummarisesRefusedTypesSorted(t *testing.T) {
	src := &DynamicSource{refused: map[schema.GroupVersionResource]*refusal{
		gvrOf("widgets"): {kindIssue: kindIssue{"widget",
			ReasonPermissionDenied}},
		gvrOf("alphas"): {kindIssue: kindIssue{"alpha",
			ReasonPermissionDenied}},
		gvrOf("betas"): {kindIssue: kindIssue{"beta",
			ReasonAPIUnavailable}},
	}}

	types, denied := src.refusedSummaryLocked()

	assert.Equal(t, "alphas.example.com,betas.example.com,"+
		"widgets.example.com", types)
	assert.Equal(t, 2, denied)
}

func TestDynamicSourceSummaryBoundsTheTypeList(t *testing.T) {
	src := &DynamicSource{refused: map[schema.GroupVersionResource]*refusal{}}
	for i := 0; i < maxLoggedRefused+5; i++ {
		src.refused[gvrOf(fmt.Sprintf("r%02d", i))] = &refusal{
			kindIssue: kindIssue{"k", ReasonPermissionDenied}}
	}

	types, _ := src.refusedSummaryLocked()

	assert.Contains(t, types, ",+5", "the rest is counted, not listed")
}

func TestDynamicSourceLogsRefusedTypesOnlyWhenTheyChange(t *testing.T) {
	src := &DynamicSource{}

	first := src.refusedChanged("a,b")
	again := src.refusedChanged("a,b")
	grown := src.refusedChanged("a,b,c")
	emptied := src.refusedChanged("")
	back := src.refusedChanged("a,b,c")

	assert.True(t, first)
	assert.False(t, again, "an unchanged list is not logged at every pass")
	assert.True(t, grown)
	assert.False(t, emptied, "an empty list is never logged")
	assert.True(t, back)
}

// A type refused for permission that a retry pass starts again stays
// in the summary until its watch syncs: the logged list must not shrink
// and grow back at every retry, which logged it again each time.
func TestDynamicSourceSummaryKeepsTypesBeingRetried(t *testing.T) {
	src := &DynamicSource{
		refused: map[schema.GroupVersionResource]*refusal{},
		running: map[schema.GroupVersionResource]*dynamicWatch{},
	}
	for _, r := range []string{"alphas", "widgets"} {
		src.refused[gvrOf(r)] = &refusal{
			kindIssue: kindIssue{"k", ReasonPermissionDenied}}
		src.noteRefusal(gvrOf(r), ReasonPermissionDenied)
	}
	before, deniedBefore := src.refusedSummaryLocked()
	require.True(t, src.refusedChanged(before))

	// The retry pass starts the watches; the API has not answered yet.
	for _, r := range []string{"alphas", "widgets"} {
		delete(src.refused, gvrOf(r))
		src.running[gvrOf(r)] = &dynamicWatch{
			hasSynced: func() bool { return false }}
	}
	during, deniedDuring := src.refusedSummaryLocked()

	assert.Equal(t, before, during)
	assert.Equal(t, deniedBefore, deniedDuring)
	assert.False(t, src.refusedChanged(during), "not logged again")

	// A retried watch that synced is granted now: no longer named.
	src.running[gvrOf("widgets")].hasSynced = func() bool { return true }
	after, _ := src.refusedSummaryLocked()
	assert.Equal(t, "alphas.example.com", after)
}

// passes returns, for the passes after the n-th permission refusal of
// gvr, how many retry passes are skipped before the next try.
func skippedPasses(src *DynamicSource, gvr schema.GroupVersionResource) int {
	skipped := 0
	for !src.denialDue(gvr) {
		skipped++
		if skipped > 100 {
			return skipped
		}
	}
	return skipped
}

func TestDynamicSourceBacksOffTypesRefusedForPermission(t *testing.T) {
	src := &DynamicSource{}
	gvr := gvrOf("widgets")
	var got []int
	for refusal := 1; refusal <= 6; refusal++ {
		src.noteRefusal(gvr, ReasonPermissionDenied)
		got = append(got, skippedPasses(src, gvr))
	}

	// Try at the next pass, then after 1, 3 and at most 7 skipped passes.
	assert.Equal(t, []int{0, 1, 3, 7, 7, 7}, got)
}

func TestDynamicSourceOtherRefusalsAreRetriedEveryPass(t *testing.T) {
	src := &DynamicSource{}
	gvr := gvrOf("widgets")
	src.noteRefusal(gvr, ReasonPermissionDenied)
	src.noteRefusal(gvr, ReasonPermissionDenied)
	src.noteRefusal(gvr, ReasonAPIUnavailable) // not a permission problem

	assert.Zero(t, skippedPasses(src, gvr))
	assert.Empty(t, src.denials)
}

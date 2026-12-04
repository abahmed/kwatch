package app

import (
	"testing"

	"github.com/stretchr/testify/require"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/health"
)

// refused is a complete coverage that refuses the needed kinds and the
// optional ones named.
func refused(needed, optional []string) health.CoverageSummary {
	c := health.CoverageSummary{Ran: true, Complete: true,
		Optional: len(optional),
		Reasons: map[string]int{health.CoveragePermissionDenied: len(
			needed) + len(optional)}}
	for _, name := range needed {
		c.UnavailableKinds = append(c.UnavailableKinds, health.CoverageKind{
			Kind: name, Reason: health.CoveragePermissionDenied})
	}
	for _, name := range optional {
		c.UnavailableKinds = append(c.UnavailableKinds, health.CoverageKind{
			Kind: name, Reason: health.CoveragePermissionDenied,
			Optional: true})
	}
	return c
}

// RBAC changed while kwatch runs: a needed kind refused later warns once
// and degrades; granted again, the degraded status clears with one
// line. Optional-only changes say nothing at the default level.
func TestCoverageNoteFollowsRBACChanges(t *testing.T) {
	out := captureKlog(t)
	sink := &fakeStatusSink{}
	var note coverageNote
	optional := []string{"rollouts.argoproj.io"}

	note.observe(sink, refused(nil, optional))
	note.observe(sink, refused(nil, append(optional, "certificates.x")))
	_, set := sink.statuses[coverageComponent]
	require.False(t, set, "optional kinds never degrade")

	note.observe(sink, refused([]string{"gateways.example"}, optional))
	note.observe(sink, refused([]string{"gateways.example"}, optional))
	require.Equal(t, recordedStatus{"degraded", "permission_denied", true},
		sink.statuses[coverageComponent])

	note.observe(sink, refused(nil, optional))
	note.observe(sink, refused(nil, optional))
	require.Equal(t, recordedStatus{"running", "", true},
		sink.statuses[coverageComponent])
	klog.Flush()

	text := out.String()
	require.Equal(t, 1, distinctLines(text, "optional kinds not watched"),
		text)
	require.Equal(t, 1, distinctLines(text, "kinds not watched "+
		"(permission_denied)"), text)
	require.Contains(t, text, "gateways.example")
	require.Equal(t, 1, distinctLines(text, "watched again"), text)
	require.Equal(t, 2, sink.calls, "one status per change")
}

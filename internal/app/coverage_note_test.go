package app

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// deniedDynamic refuses three kinds: a Gateway API kind kwatch's checks
// need and two optional custom resources.
func deniedDynamic(complete bool) fakeDynamic {
	return fakeDynamic{kube.DynamicStatus{
		Ran: true, Complete: complete, Unavailable: 3, OptionalDenied: 2,
		Reasons: map[string]int{kube.ReasonPermissionDenied: 3},
		Kinds: []kube.DynamicKind{
			{Resource: "certificates.cert-manager.io",
				Reason: kube.ReasonPermissionDenied, Optional: true},
			{Resource: "gateways.gateway.networking.k8s.io",
				Reason: kube.ReasonPermissionDenied},
			{Resource: "rollouts.argoproj.io",
				Reason: kube.ReasonPermissionDenied, Optional: true},
		},
	}}
}

// optionalDynamic refuses only optional custom resources, as a default
// least-privilege install does.
func optionalDynamic() fakeDynamic {
	return fakeDynamic{kube.DynamicStatus{
		Ran: true, Complete: true, Unavailable: 2, OptionalDenied: 2,
		Reasons: map[string]int{kube.ReasonPermissionDenied: 2},
		Kinds: []kube.DynamicKind{
			{Resource: "certificates.cert-manager.io",
				Reason: kube.ReasonPermissionDenied, Optional: true},
			{Resource: "rollouts.argoproj.io",
				Reason: kube.ReasonPermissionDenied, Optional: true},
		},
	}}
}

func TestCoverageNoteWarnsOnceAfterFirstCompleteDiscovery(t *testing.T) {
	out := captureKlog(t)
	sink := &fakeStatusSink{}
	source := &fakeAvailability{}
	h := newSourceHealth(sink, source).withCoverage(coveragePublisher{
		sink: &fakeCoverageSink{}, typed: source,
		dynamic: deniedDynamic(false),
	})

	h.report() // discovery not complete yet: nothing to say
	klog.Flush()
	require.NotContains(t, out.String(), "kinds not watched")

	h.coverage.dynamic = deniedDynamic(true)
	h.report()
	h.report()
	klog.Flush()

	text := out.String()
	// klog writes a warning to every lower severity stream as well.
	require.Equal(t, 1, distinctLines(text, "kinds not watched"), text)
	require.Contains(t, text, "3 kinds not watched (permission_denied), "+
		"1 of them needed by kwatch's checks: "+
		"gateways.gateway.networking.k8s.io;")
	require.Contains(t, text, "2 optional: certificates.cert-manager.io, "+
		"rollouts.argoproj.io; set rbac.mode=full")
	require.Less(t, strings.Index(text, "gateways."),
		strings.Index(text, "certificates."), "needed kinds come first")
	require.True(t, strings.HasPrefix(text, "W"), "must be a warning: "+text)
}

func TestCoverageNoteOnlyOptionalKindsIsOneInfoLine(t *testing.T) {
	out := captureKlog(t)
	sink := &fakeStatusSink{}
	source := &fakeAvailability{}
	h := newSourceHealth(sink, source).withCoverage(coveragePublisher{
		sink: &fakeCoverageSink{}, typed: source, dynamic: optionalDynamic(),
	})

	h.report()
	h.report()
	klog.Flush()

	text := out.String()
	require.Equal(t, 1, distinctLines(text, "optional kinds not watched"),
		text)
	require.True(t, strings.HasPrefix(text, "I"), "must be info: "+text)
	require.NotContains(t, text, "\nW", "no warning")
	require.Contains(t, text, "set rbac.mode=full to watch them")
	require.Contains(t, text, "optional=2")
	require.Contains(t, text, "rollouts.argoproj.io")
	_, set := sink.statuses[coverageComponent]
	require.False(t, set, "optional kinds never degrade the coverage")
}

// distinctLines counts the different lines of text containing sub.
func distinctLines(text, sub string) int {
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, sub) {
			seen[line] = true
		}
	}
	return len(seen)
}

func TestCoverageNotePublishesADegradedButAvailableComponent(t *testing.T) {
	_ = captureKlog(t)
	sink := &fakeStatusSink{}
	source := &fakeAvailability{}
	h := newSourceHealth(sink, source).withCoverage(coveragePublisher{
		sink: &fakeCoverageSink{}, typed: source,
		dynamic: deniedDynamic(true),
	})

	h.report()

	got := sink.statuses[coverageComponent]
	require.Equal(t, recordedStatus{
		"degraded", "permission_denied", true}, got,
		"a needed kind refused: degraded but available, /health stays ok")
}

func TestCoverageNoteIsSilentWhenNothingIsDenied(t *testing.T) {
	out := captureKlog(t)
	sink := &fakeStatusSink{}
	source := &fakeAvailability{}
	h := newSourceHealth(sink, source).withCoverage(coveragePublisher{
		sink: &fakeCoverageSink{}, typed: source,
		dynamic: fakeDynamic{kube.DynamicStatus{Complete: true}},
	})

	h.report()
	klog.Flush()

	require.NotContains(t, out.String(), "kinds not watched")
	_, set := sink.statuses[coverageComponent]
	require.False(t, set)
}

func TestCoverageWarningCapsTheKindList(t *testing.T) {
	coverage := health.CoverageSummary{Optional: 2,
		Reasons: map[string]int{health.CoveragePermissionDenied: 14}}
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h",
		"i", "j"} {
		coverage.UnavailableKinds = append(coverage.UnavailableKinds,
			health.CoverageKind{
				Kind: name, Reason: health.CoveragePermissionDenied})
	}
	got := coverageWarning(coverage)
	require.Contains(t, got, "14 kinds not watched (permission_denied), "+
		"12 of them needed by kwatch's checks: "+
		"a, b, c, d, e, f, g, h and 4 more;")
	require.Contains(t, got, "2 optional: 2 not listed (see /health);")
}

package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/health"
)

// coverageComponent is the /health entry that says kinds kwatch's checks
// need are not watched for lack of permission. It reads "degraded" but
// is available: monitoring runs, it only sees less than it should.
const coverageComponent = "coverage"

// maxNotedKinds is how many kind names the note lists, per
// group (needed, optional).
const maxNotedKinds = 8

// coverageNote tells the operator which kinds discovery could not watch
// because RBAC refuses them. With the chart's default
// rbac.mode=least-privilege that is every custom resource, and nothing
// else says so: detectors for those kinds stay silent and the
// permission audit only knows the built-in kinds.
//
// Optional kinds (health.CoverageKind.Optional), the ones that role
// leaves out on purpose, are an INFO line and leave health alone. Only
// a refused kind kwatch's checks need is a warning and degrades the
// coverage component, the same rule as the dashboard's kwatch page.
//
// RBAC can change while kwatch runs, so every complete coverage is
// judged again, and each change of the refused sets is one line: a
// needed kind newly refused warns and degrades, the last one granted
// again says so and clears the degraded status. A later change of the
// optional kinds only is logged at verbosity 2.
type coverageNote struct {
	// told is set once a complete discovery was judged; needed and
	// optional are the refused sets it judged (deniedKey).
	told             bool
	needed, optional string
}

// observe judges the published coverage. It does nothing until
// discovery is complete, nor while the refused sets stay the same.
func (n *coverageNote) observe(
	sink sourceStatusSink, coverage health.CoverageSummary,
) {
	if !coverage.Ran || !coverage.Complete {
		return
	}
	needed, optional := deniedKey(coverage, false), deniedKey(coverage, true)
	first := !n.told
	neededChanged := first || needed != n.needed
	optionalChanged := first || optional != n.optional
	n.told, n.needed, n.optional = true, needed, optional
	switch {
	case neededChanged && coverage.NeededDenied() > 0:
		klog.Warning(coverageWarning(coverage))
		setCoverageStatus(sink, "degraded", "permission_denied")
	case neededChanged && !first:
		klog.InfoS("kinds kwatch's checks need are watched again",
			"component", coverageComponent)
		setCoverageStatus(sink, "running", "")
	case optionalChanged && coverage.Optional > 0:
		klog.V(optionalVerbosity(first)).InfoS("optional kinds not "+
			"watched: kwatch's role leaves them out on purpose; set "+
			"rbac.mode=full to watch them",
			"component", coverageComponent,
			"optional", coverage.Optional,
			"kinds", deniedList(coverage, true))
	}
}

// optionalVerbosity is the level of the optional kinds' line: default
// for the first complete discovery, 2 for a later change.
func optionalVerbosity(first bool) klog.Level {
	if first {
		return 0
	}
	return 2
}

// setCoverageStatus publishes the coverage component, which stays
// available either way.
func setCoverageStatus(sink sourceStatusSink, state, reason string) {
	if sink != nil {
		sink.SetComponentStatus(coverageComponent, state, reason, true)
	}
}

// deniedKey identifies the refused kinds that are optional (or
// needed): their count and the ones listed by name.
func deniedKey(coverage health.CoverageSummary, optional bool) string {
	total := coverage.NeededDenied()
	if optional {
		total = coverage.Optional
	}
	if total == 0 {
		return ""
	}
	var names []string
	for _, k := range coverage.UnavailableKinds {
		if k.Reason == health.CoveragePermissionDenied &&
			k.Optional == optional {
			names = append(names, k.Kind)
		}
	}
	sort.Strings(names)
	return strconv.Itoa(total) + ":" + strings.Join(names, ",")
}

// coverageWarning words the warning: how many kinds are not watched,
// the ones kwatch's checks need first, then the optional ones, and how
// to watch each.
func coverageWarning(coverage health.CoverageSummary) string {
	total := coverage.Reasons[health.CoveragePermissionDenied]
	text := fmt.Sprintf("%d kinds not watched (permission_denied), "+
		"%d of them needed by kwatch's checks: %s; add them to kwatch's "+
		"ClusterRole (the dashboard's kwatch page lists the rules)",
		total, coverage.NeededDenied(), deniedList(coverage, false))
	if coverage.Optional > 0 {
		text += fmt.Sprintf("; %d optional: %s; set rbac.mode=full to "+
			"watch custom resources", coverage.Optional,
			deniedList(coverage, true))
	}
	return text
}

// deniedList names the listed permission_denied kinds that are optional
// (or needed), at most maxNotedKinds, and counts the rest.
func deniedList(coverage health.CoverageSummary, optional bool) string {
	var names []string
	for _, k := range coverage.UnavailableKinds {
		if k.Reason == health.CoveragePermissionDenied &&
			k.Optional == optional {
			names = append(names, k.Kind)
		}
	}
	total := coverage.NeededDenied()
	if optional {
		total = coverage.Optional
	}
	shown := names[:min(len(names), maxNotedKinds)]
	list := strings.Join(shown, ", ")
	switch more := total - len(shown); {
	case more > 0 && len(shown) == 0:
		list = fmt.Sprintf("%d not listed (see /health)", more)
	case more > 0:
		list = fmt.Sprintf("%s and %d more", list, more)
	}
	return list
}

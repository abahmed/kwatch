package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A component that watches the hardware (a storage driver's health
// monitor, a node problem reporter) says on the claim or node what broke,
// as a Warning event or a condition kwatch has no detector for. Alone it
// is a note. When a pod that uses the object fails with an error of the
// same kind, both sides name one fault, and the object is the cause.

// volumeFaultText is a driver or health monitor calling a volume broken.
var volumeFaultText = regexp.MustCompile(`not accessible|inaccessible|` +
	`volume .*(?:is|was) (?:lost|degraded|unhealthy|corrupted)`)

// diskErrorText is a program or kubelet whose reads or writes fail. A
// read-only or full disk has rows of its own.
var diskErrorText = regexp.MustCompile(`input/output error|\beio\b|` +
	`stale (?:nfs )?file handle|structure needs cleaning|` +
	`transport endpoint is not connected`)

// networkFaultText is a kernel that drops packets or cannot release a
// network device.
var networkFaultText = regexp.MustCompile(`conntrack: table full|` +
	`neighbou?r(?: table|: .*table) overflow|unregister_netdevice|` +
	`netdev watchdog`)

// sandboxNetworkText is a pod whose network cannot be set up.
var sandboxNetworkText = regexp.MustCompile(
	`failed to set ?up (?:pod )?network for sandbox`)

var reportedFaultRules = []Rule{
	{
		Row: Row{Name: RuleVolumeReportedFaulty,
			Cause: Side{Kind: kube.KindPVC}, Link: LinkMounts,
			Effect: podSide(podFailures...), Prior: 0.8},
		When:  diskFailsAsReported,
		Says:  "is reported as not accessible by its storage driver",
		About: "a storage problem",
	},
	{
		Row: Row{Name: RuleNodeNetworkFault,
			Cause: Side{Kind: kube.KindNode}, Link: LinkRunsOn,
			Effect: podSide(append([]detection.Mode{
				detection.ModeNetwork}, podFailures...)...),
			// The node says it drops packets, not whose: a cause that
			// stops this very call (a policy, a Service with no
			// endpoint) wins.
			Prior: 0.5},
		When:  nodeDropsCallsAsReported,
		Says:  "reports a kernel network fault",
		About: "a node problem",
	},
}

// diskFailsAsReported is a claim its driver calls inaccessible, under a
// pod that fails on input/output errors.
func diskFailsAsReported(v *view, claim, effect inventory.EntityID) bool {
	return v.reports(claim, volumeFaultText) &&
		diskErrorText.MatchString(v.failureText(effect))
}

// nodeDropsCallsAsReported is a node whose kernel drops or cannot set up
// connections, under a pod whose calls time out or whose network cannot
// be set up. A refused call was answered, so its packets got through.
func nodeDropsCallsAsReported(
	v *view, node, effect inventory.EntityID,
) bool {
	if !v.reports(node, networkFaultText) {
		return false
	}
	text := v.failureText(effect)
	return endpointClass(text) == endpointUnreachable ||
		sandboxNetworkText.MatchString(text)
}

// reports is whether an active finding of id quotes text of the fault.
func (v *view) reports(
	id inventory.EntityID, fault *regexp.Regexp,
) bool {
	for _, f := range v.s.Findings[id] {
		for _, e := range f.Evidence {
			if fault.MatchString(strings.ToLower(e.Value)) {
				return true
			}
		}
	}
	return false
}

// failureText is the lower-case error text of the failing pod.
func (v *view) failureText(effect inventory.EntityID) string {
	if pod, ok := v.podOf(effect); ok {
		return strings.ToLower(v.unitErrorText(pod))
	}
	return strings.ToLower(v.errorText(effect))
}

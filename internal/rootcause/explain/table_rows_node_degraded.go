package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// nodeDegradedRows cover a node that still serves but struggles: a
// kubelet that falls behind its pods, a container runtime that errors,
// a node whose tasks stall on CPU, memory or disk, a kubelet evicting
// pods, and any other node condition that is True. Weaker than a node
// that is down: the pods it hurts have many other causes, so the node
// needs a failing pod on it, and a node that is only strained never
// counts as broken (see view.broken). A rate of runtime errors is
// weaker still (nodeTextRows).
var nodeDegradedRows = append([]Row{{
	Name: "node-degraded",
	Cause: Side{Kind: kube.KindNode, Modes: []detection.Mode{
		detection.ModePLEGSlow,
		detection.ModePressureStall, detection.ModeEvicting}},
	Link:   LinkRunsOn,
	Effect: podSide(nodeDegradedEffects...),
	Prior:  0.55,
}, {
	// Any other condition is a name kwatch knows little more of. One
	// workload that fails beside it, with its own config or a silent
	// crash, is that workload's failure; failures of two workloads on
	// the node are the node's pattern.
	Name: "node-degraded",
	Cause: Side{Kind: kube.KindNode, Modes: []detection.Mode{
		detection.ModeNodeCondition}},
	Link:   LinkRunsOn,
	Effect: podSide(nodeDegradedEffects...),
	Prior:  0.55, MinWorkloads: 2,
}, nodePullThrottledRow}, nodeTextRows...)

// nodeDegradedEffects are the failures a struggling node gives its pods.
var nodeDegradedEffects = []detection.Mode{
	detection.ModeNotReady, detection.ModeProbe,
	detection.ModeCreating, detection.ModeCreateError,
	detection.ModeCrashLoop, detection.ModeEvicted,
	detection.ModeRestarting,
}

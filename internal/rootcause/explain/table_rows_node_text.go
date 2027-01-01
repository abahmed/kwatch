package explain

import (
	"regexp"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A node can report a fault that only some of what runs on it meets: a
// rate of errors on its network card or in its container runtime, a
// garbage collection that freed too little. Its pods fail for many
// other reasons, so such a node explains a pod's crash, probe or pull
// only when the pod's own error is of the node's kind: a call that
// failed or timed out, the runtime's words, a disk with no space left.
// What only the node's machinery does for a pod (set it up, evict it)
// needs no words.

// SignalRuntime is an error in the words of the container runtime: it
// could not create, start or stop a container, or the kubelet could not
// run a probe through it.
const SignalRuntime Signal = "runtime-error"

// runtimeWords match SignalRuntime in lower-case text.
var runtimeWords = regexp.MustCompile(`oci runtime|\brunc (?:create|run|` +
	`exec|start)\b|failed to create (?:containerd|shim) task|failed to ` +
	`create task for container|error during container init|unable to ` +
	`start container process|container runtime is down|pleg is not ` +
	`healthy|failed to (?:create|start|stop|kill) container|cannot ` +
	`connect to the docker daemon|probe errored|failed to exec in ` +
	`container`)

// nodeDiskModes are the node modes of a disk that is, or may be, full.
var nodeDiskModes = []detection.Mode{detection.ModeDiskPressure,
	detection.ModeDisk, detection.ModeFilesystem, detection.ModeInodes}

// nodeTextRows are the node rows whose effect must say what the node
// did to it.
var nodeTextRows = []Row{
	nodeRateRow("node-network", detection.ModeNetworkErrors, 0.7,
		podSide(detection.ModeCreating, detection.ModeCreateError,
			detection.ModeNetwork)),
	nodeRateRow("node-network", detection.ModeNetworkErrors, 0.7,
		Side{Kind: kube.KindPod, Signal: SignalConnection,
			Modes: []detection.Mode{detection.ModeNotReady,
				detection.ModeProbe, detection.ModeCrashLoop}}),
	nodeRateRow("node-degraded", detection.ModeRuntimeErrors, 0.55,
		podSide(detection.ModeCreating, detection.ModeCreateError,
			detection.ModeEvicted)),
	nodeRateRow("node-degraded", detection.ModeRuntimeErrors, 0.55,
		Side{Kind: kube.KindPod, Signal: SignalRuntime,
			Modes: []detection.Mode{detection.ModeNotReady,
				detection.ModeProbe, detection.ModeCrashLoop,
				detection.ModeRestarting}}),
	{
		// A garbage collection that freed too little leaves room for
		// most pulls: one the disk refused says so.
		Name:  "node-disk-pressure",
		Cause: Side{Kind: kube.KindNode, Modes: nodeDiskModes},
		Link:  LinkRunsOn,
		Effect: Side{Kind: kube.KindPod, Signal: SignalDiskFull,
			Modes: []detection.Mode{detection.ModeCreateError,
				detection.ModeImagePull}},
		Prior: 0.6,
	},
}

// nodeRateRow is a row named name that blames a node in mode for the
// pods on it that effect matches.
func nodeRateRow(
	name string, mode detection.Mode, prior float64, effect Side,
) Row {
	return Row{Name: name,
		Cause: Side{Kind: kube.KindNode, Modes: []detection.Mode{mode}},
		Link:  LinkRunsOn, Effect: effect, Prior: prior}
}

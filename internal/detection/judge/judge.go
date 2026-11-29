package judge

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ErrorExit reports a container whose last run ended with a known
// non-zero exit code, for any cause: a crash, a memory kill or a stop
// by signal all count. A missing or non-numeric code is not an error.
func ErrorExit(e inventory.Entity) bool {
	code, ok := lastExitCode(e)
	return ok && code != 0
}

// CleanExit reports a container whose last run ended normally: its
// reason is Completed, or its exit code is 0. A run with no known code
// and another reason is not clean.
func CleanExit(e inventory.Entity) bool {
	if text(e, kube.AttrLastReason) == reasons.Completed {
		return true
	}
	code, ok := lastExitCode(e)
	return ok && code == 0
}

// CrashExit reports a container whose last run ended on its own with an
// error, as reasons.CrashExit judges its known exit code and reason: a
// stop by signal or a memory kill is not one.
func CrashExit(e inventory.Entity) bool {
	code, ok := lastExitCode(e)
	return ok && reasons.CrashExit(int(code), text(e, kube.AttrLastReason))
}

// MemoryLimit is a container's memory limit in bytes; ok is false when
// it has none. A missing limit and a limit of 0 or less are both none:
// Kubernetes reads a zero quantity as unset, so the container may use
// all the memory of its node.
func MemoryLimit(e inventory.Entity) (limit float64, ok bool) {
	limit, ok = number(e, kube.AttrMemoryLimit)
	if !ok || limit <= 0 {
		return 0, false
	}
	return limit, true
}

// HasMemoryLimit reports a container with a memory limit, as
// MemoryLimit judges it.
func HasMemoryLimit(e inventory.Entity) bool {
	_, ok := MemoryLimit(e)
	return ok
}

// NoneReady reports a workload or Service that wants pods and has none
// ready: wanted is its desired replicas or its endpoints, ready those
// that are ready. One scaled to zero wants none, so it is not down.
func NoneReady[N ~int | ~float64](ready, wanted N) bool {
	return wanted != 0 && ready <= 0
}

// NoReadyPods ends the provisioner workload evidence of a claim when the
// workload serving its provisioner has no ready pod: "deployment
// kube-system/ebs-csi-controller, no ready pods".
const NoReadyPods = ", no ready pods"

// ProvisionerDown reports provisioner workload evidence that ends with
// NoReadyPods, and the workload it names without that ending.
func ProvisionerDown(evidence string) (workload string, down bool) {
	return strings.CutSuffix(evidence, NoReadyPods)
}

// ContainerName is a container's own name: what follows the last slash
// in its "<pod>/<container>" entity name, or the whole name when it has
// none. Kubernetes names hold no slash, so the pod part never does.
func ContainerName(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[i+1:]
	}
	return name
}

// lastExitCode is the exit code of a container's last finished run.
func lastExitCode(e inventory.Entity) (float64, bool) {
	return number(e, kube.AttrLastExitCode)
}

func number(e inventory.Entity, name string) (float64, bool) {
	attribute, ok := e.Attribute(name)
	if !ok {
		return 0, false
	}
	return attribute.Value.AsNumber()
}

func text(e inventory.Entity, name string) string {
	attribute, ok := e.Attribute(name)
	if !ok {
		return ""
	}
	return attribute.Value.AsText()
}

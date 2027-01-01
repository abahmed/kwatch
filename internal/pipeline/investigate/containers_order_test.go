package investigate

import (
	"slices"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// sidecarPod is a pod of five containers whose crashing app container,
// worker, sorts after four sidecars by name. With sidecarFails, the
// mesh proxy's last run also exited non-zero.
func sidecarPod(
	t *testing.T, sidecarFails bool,
) (inventory.Reader, incident.Incident, inventory.EntityID) {
	t.Helper()
	dep := inventory.CoreID(kube.KindDeployment, "shop", "orders")
	rs := inventory.CoreID(kube.KindReplicaSet, "shop", "orders-7f")
	pod := inventory.CoreID(kube.KindPod, "shop", "orders-7f-a")
	obs := []inventory.Observation{
		observed(pod, map[string]inventory.Value{
			kube.AttrPhase: text("Running")}),
		related(rs, inventory.OwnedBy, dep),
		related(pod, inventory.OwnedBy, rs),
	}
	var worker inventory.EntityID
	for _, name := range []string{"mesh-init", "mesh-proxy",
		"secrets-agent", "secrets-init", "worker"} {
		c := kube.ContainerID("shop", pod.Name, name)
		code := "0"
		if name == "mesh-proxy" && sidecarFails {
			code = "1"
		}
		attrs := map[string]inventory.Value{kube.AttrLastExitCode: text(code)}
		if name == "worker" {
			worker = c
			attrs = map[string]inventory.Value{
				kube.AttrLastExitCode: text("1"),
				kube.AttrRestarts:     num(7),
				kube.AttrStateReason:  text("CrashLoopBackOff"),
			}
		}
		obs = append(obs, observed(c, attrs), related(c, inventory.PartOf, pod))
	}
	model := testModel(t, obs...)
	p := incidentOf(dep, finding(worker, string(detection.ModeCrashLoop)))
	return model, p, worker
}

func TestCrashingContainerBehindFourSidecarsIsRead(t *testing.T) {
	model, p, worker := sidecarPod(t, false)
	pod := inventory.CoreID(kube.KindPod, "shop", "orders-7f-a")
	got := containersOf(model, p, pod)
	if len(got) != maxReportContainers {
		t.Fatalf("containers = %v, want %d", got, maxReportContainers)
	}
	if got[0] != worker {
		t.Errorf("containers = %v, want the crashing worker first", got)
	}
	why := confirmCrashExit(model, p, nil, signature{})
	if !strings.Contains(why, "worker") {
		t.Errorf("confirmCrashExit = %q, want the worker's exit", why)
	}
	var labels []string
	for _, s := range readPodState(t.Context(), Sources{Model: model}, p) {
		for _, f := range s.Facts {
			labels = append(labels, f.Label)
		}
	}
	if !slices.ContainsFunc(labels, func(l string) bool {
		return strings.HasPrefix(l, "worker: ")
	}) {
		t.Errorf("pod facts %v name no fact of worker", labels)
	}
}

func TestSidecarExitDoesNotConfirmTheCrashOfItsApp(t *testing.T) {
	model, p, _ := sidecarPod(t, true)
	why := confirmCrashExit(model, p, nil, signature{})
	if !strings.Contains(why, "worker") ||
		strings.Contains(why, "mesh-proxy") {
		t.Errorf("confirmCrashExit = %q, want the worker's exit", why)
	}
}

func TestNonZeroExitIsReadBeforeCleanSidecars(t *testing.T) {
	model, _, _ := sidecarPod(t, true)
	pod := inventory.CoreID(kube.KindPod, "shop", "orders-7f-a")
	got := containersOf(model, incident.Incident{}, pod)
	names := make([]string, 0, len(got))
	for _, c := range got {
		_, name := splitName(c.Name)
		names = append(names, name)
	}
	want := []string{"mesh-proxy", "worker", "mesh-init", "secrets-agent"}
	if !slices.Equal(names, want) {
		t.Errorf("containers = %v, want %v", names, want)
	}
}

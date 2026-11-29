package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// componentPodCase fails a control-plane component and its own pod.
func componentPodCase(
	name string, component inventory.EntityID, mode detection.Mode,
) rowCase {
	return rowCase{row: "component-pod-" + name, want: component.String(),
		build: func(f *fixture) inventory.EntityID {
			f.fail(component, mode, failingH, 1, "")
			pod := f.workload("kube-system", name, 1)[0]
			f.observe(pod, map[string]inventory.Value{
				kube.AttrLabels: inventory.Text(
					"component=" + name + ",tier=control-plane")})
			f.fail(pod, detection.ModeCrashLoop, failingH, 2, "")
			return pod
		}}
}

var controlPlaneRowCases = []rowCase{
	componentPodCase("etcd", kube.Etcd, "Unavailable.Etcd"),
	componentPodCase("kube-scheduler", kube.Scheduler,
		"Unavailable.Scheduler"),
	componentPodCase("kube-controller-manager", kube.ControllerManager,
		"Unavailable.ControllerManager"),
	{row: "scheduler-unavailable", want: "scheduler//kube-scheduler",
		build: func(f *fixture) inventory.EntityID {
			f.fail(kube.Scheduler, "Unavailable.Scheduler", failingH, 1, "")
			var first inventory.EntityID
			for _, name := range []string{"api", "service-a"} {
				pod := f.workload("shop", name, 1)[0]
				f.fail(pod, "Pending", degradedH, 2, "")
				if first.IsZero() {
					first = pod
				}
			}
			return first
		}},
	{row: "controller-failing",
		want: "controller-manager//kube-controller-manager",
		build: func(f *fixture) inventory.EntityID {
			f.fail(kube.ControllerManager, "Unavailable.ControllerManager",
				failingH, 1, "")
			f.workload("shop", "api", 1)
			f.workload("shop", "service-a", 1)
			api := inventory.CoreID(kube.KindDeployment, "shop", "api")
			serviceA := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
			f.fail(api, "NotReconciling", degradedH, 2, "")
			f.fail(serviceA, "NotReconciling", degradedH, 2, "")
			return api
		}},
	{row: "etcd-unavailable", want: "etcd//etcd",
		build: func(f *fixture) inventory.EntityID {
			f.fail(kube.Etcd, "Unavailable.Etcd", failingH, 1, "")
			f.fail(kube.APIServer, "Unavailable.APIServer", failingH, 2, "")
			return kube.APIServer
		}},
	{row: "webhook-slows-api",
		want: "validatingwebhookconfiguration//policy",
		build: func(f *fixture) inventory.EntityID {
			hook := inventory.CoreID(kube.KindValidatingHook, "", "policy")
			f.add(hook)
			f.fail(hook, "Webhook.Slow", degradedH, 1, "")
			f.fail(kube.APIServer, "Latency.APIServer.Writes", degradedH,
				2, "")
			return kube.APIServer
		}},
}

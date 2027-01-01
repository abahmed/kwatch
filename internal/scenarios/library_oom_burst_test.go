package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// oomBurstScenarios are workloads killed at their memory limit again
// and again whose log also bursts with errors.
func oomBurstScenarios() []scenario {
	return []scenario{oomAtLimitThenLogBurst()}
}

// oomAtLimitThenLogBurst: a single-replica Deployment with a 400Mi
// limit is OOM-killed every hour, each run starting at 330Mi and ending
// at the limit, and restarts at once. Just after the third kill its log
// bursts with errors. The memory limit is what kills it; the burst is
// the newest symptom, not the story, and the workload is not "up".
func oomAtLimitThenLogBurst() scenario {
	return scenario{
		expect: expectation{
			Name: "oom-at-limit-then-log-burst",
			Description: "A Deployment is OOM-killed at its 400Mi limit " +
				"every hour and restarts at once; just after the " +
				"third kill its log bursts with errors.",
			Root: "deployment/shop/service-d", Tier: "notify",
			MaxMessages:  6,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(20 * time.Minute),
		},
		build: buildOOMAtLimitThenLogBurst,
	}
}

func buildOOMAtLimitThenLogBurst(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("shop", "service-d",
		"registry.example.com/service-d:2.0", 1)
	configTemplate(w, memoryRequestLimit("300Mi", "400Mi"))
	c.list(w.objects())
	c.list(w.pod(0, "n1"))
	logs := &logWindows{id: inventory.CoreID(kube.KindDeployment, "shop",
		w.deployment.Name)}
	for kill := int32(1); kill <= 3; kill++ {
		logs.sample(c, time.Hour, 1)
		oomKilledAtLimit(c, w, kill, time.Hour)
	}
	// The burst is the newest failure when the first message is written.
	c.after(30 * time.Second)
	logs.sample(c, 8*time.Minute, 260)
	logs.sample(c, 20*time.Minute, 1)
}

// memoryRequestLimit sets the container's memory request and limit.
func memoryRequestLimit(request, limit string) func(*corev1.PodSpec) {
	return func(spec *corev1.PodSpec) {
		spec.Containers[0].Resources = corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceMemory: resource.MustParse(request)},
			Limits: corev1.ResourceList{
				corev1.ResourceMemory: resource.MustParse(limit)},
		}
	}
}

// oomKilledAtLimit records the kill-th OOM kill of the only pod of w
// after a run of ran: it restarts at once and runs ready again, and the
// kubelet's history shows the run near its 400Mi limit throughout.
func oomKilledAtLimit(
	c *cluster, w *workload, kill int32, ran time.Duration,
) {
	pod := w.pod(0, "n1", runningAgain(137, "", kill),
		func(c *cluster, pod *corev1.Pod) {
			last := pod.Status.ContainerStatuses[0].LastTerminationState
			last.Terminated.Reason = "OOMKilled"
			last.Terminated.StartedAt = metav1.NewTime(c.now.Add(-ran))
		})
	c.update(pod)
	mib := float64(1 << 20)
	c.emit(inventory.Observation{
		Kind: inventory.Observed, Source: kube.StatsSource, At: c.now,
		Entity: kube.ContainerID(pod.Namespace, pod.Name, "app"),
		Attributes: map[string]inventory.Value{
			kube.AttrMemoryPeak24h:      inventory.Number(398 * mib),
			kube.AttrMemoryPrevStart:    inventory.Number(330 * mib),
			kube.AttrMemoryPrevPeak:     inventory.Number(398 * mib),
			kube.AttrMemoryPrevEnded:    inventory.Time(c.now),
			kube.AttrMemoryPrevSeconds:  inventory.Number(ran.Seconds()),
			kube.AttrMemoryPrevDrawdown: inventory.Number(3),
		},
	})
}

// logWindows samples the log of a workload every two minutes, each
// window against those before it.
type logWindows struct {
	id      inventory.EntityID
	windows [][]string
}

// sample records a window of n errors every two minutes for d.
func (l *logWindows) sample(c *cluster, d time.Duration, n int) {
	for spent := time.Duration(0); spent < d; spent += 2 * time.Minute {
		l.windows = append(l.windows, errorWindow(n,
			ordersRefused))
		if len(l.windows) > 30 {
			l.windows = l.windows[1:]
		}
		c.emit(kube.LogSampleObservation(l.id, c.now, l.windows))
		c.after(2 * time.Minute)
	}
}

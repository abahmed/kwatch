package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// initCrashPageScenarios are routed workloads held in Init for hours.
func initCrashPageScenarios() []scenario {
	return []scenario{initCrashLoopPagesForHours(),
		initCrashCallsDownService(), crashLoopPodReplaced(),
		initFetchFromUnpullableBackend(), initFetchBackendPullFlaps(),
		initFetchFromMissingTagBackend()}
}

// initCrashLoopPagesForHours: both replicas of a routed Deployment are
// stuck in Init:CrashLoopBackOff for three hours. Their init container
// waits for the model-builder Service, whose only pod cannot pull its
// image, gives up after five minutes and fails; the kubelet's back-off
// grows to five minutes. The Ingress loses every backend, so the
// incident pages. The init container waits for model-builder, whose
// pod fails, so service-a's failures are model-builder's incident from
// the first wait on, through every back-off between two waits: one
// cause, one incident, and the page does not swing to the digest and
// back.
func initCrashLoopPagesForHours() scenario {
	return scenario{
		expect: expectation{
			Name: "init-crash-loop-pages-for-hours",
			Description: "The init container of both replicas of a " +
				"routed Deployment waits for a Service whose pod " +
				"cannot pull its image, then fails, for three hours " +
				"with the back-off growing to five minutes; the page " +
				"does not swing to the digest and back.",
			Root: "deployment/shop/model-builder",
			Tier: "page", MaxMessages: 5, MaxPages: 2, Alone: true,
			MustNotBlame: []string{"node//n1", "node//n2"},
			Tail:         duration(10 * time.Minute),
		},
		build: buildInitCrashPage,
	}
}

// initRunTime is how long the init container runs before it fails.
const initRunTime = 5*time.Minute + 30*time.Second

// initCrashMessage is what the failing init container prints.
const initCrashMessage = "Error: model download failed: timed out"

func buildInitCrashPage(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "service-a",
		"registry.example.com/service-a:6", 2)
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.InitContainers = []corev1.Container{{
			Name: "fetch-model", Image: "registry.example.com/fetch:2",
			Env: []corev1.EnvVar{{Name: "MODEL_URL",
				Value: "http://" + c.n("model-builder") + ":8080"}},
		}}
	})
	c.list(w.objects())
	modelBuilderDown(c)
	born := createdAt(c.start)
	pods := []*corev1.Pod{w.pod(0, "n1", born), w.pod(1, "n2", born)}
	c.list(pods[0], pods[1], clusterService(c, "shop", "service-a", 8080),
		trafficSlice(c, "service-a", pods...),
		trafficIngress(c, "service-a", ""),
		clusterHPA(c, "shop", "service-a", "True", "ValidMetricFound", ""))
	c.after(time.Minute)
	hpa := clusterHPA(c, "shop", "service-a", "False",
		"FailedGetResourceMetric", metricsServerFailure)
	c.update(hpa)
	backoff := 10 * time.Second
	for restarts := int32(1); c.now.Before(c.start.Add(3 * time.Hour)); {
		initCrashTurn(c, w, restarts, initCrashMessage)
		c.warn(c.warningEvent(hpa, "HorizontalPodAutoscaler",
			"FailedGetResourceMetric", metricsServerFailure,
			"horizontal-pod-autoscaler", restarts))
		c.after(backoff)
		backoff = min(2*backoff, 5*time.Minute)
		restarts++
	}
}

// initCrashTurn shows one run of the init container on both pods: it
// runs for initRunTime, fails with Error, and waits out the back-off.
// Nothing is ready, so the Service has no endpoint.
func initCrashTurn(
	c *cluster, w *workload, restarts int32, message string,
) {
	nodes := []string{"n1", "n2"}
	born := createdAt(c.start)
	for i, node := range nodes {
		c.update(w.pod(i, node, born, initRun(message, restarts-1, 0)))
	}
	w.setReady(0)
	c.update(w.objects())
	c.update(trafficSlice(c, "service-a"))
	c.after(initRunTime)
	for i, node := range nodes {
		c.update(w.pod(i, node, born,
			initRun(message, restarts, initRunTime)))
	}
	c.after(5 * time.Second)
	for i, node := range nodes {
		c.update(w.pod(i, node, born, initCrashLoop(message, restarts)))
	}
}

// initRun is a pod whose init container runs (ran zero) or has just
// exited with Error, printing message, after a run of ran, after
// restarts earlier runs.
func initRun(message string, restarts int32, ran time.Duration) podState {
	return func(c *cluster, pod *corev1.Pod) {
		initCrashLoop(message, restarts)(c, pod)
		status := &pod.Status.InitContainerStatuses[0]
		status.RestartCount = restarts
		now := metav1.NewTime(c.now)
		if ran == 0 {
			status.Started = boolPtr(true)
			status.State = corev1.ContainerState{
				Running: &corev1.ContainerStateRunning{StartedAt: now},
			}
			return
		}
		status.State = corev1.ContainerState{Terminated: &corev1.
			ContainerStateTerminated{ExitCode: 1, Reason: "Error",
			Message:    message,
			StartedAt:  metav1.NewTime(c.now.Add(-ran)),
			FinishedAt: now}}
	}
}

// modelBuilderDown lists the model-builder Service the init container
// downloads from, its only pod unable to pull its image.
func modelBuilderDown(c *cluster) {
	b := c.deployment("shop", "model-builder",
		"registry.example.com/model-builder:9", 1)
	b.setReady(0)
	c.list(b.objects())
	c.list(b.pod(0, "n2", waiting("ImagePullBackOff",
		"Back-off pulling image model-builder:9")),
		clusterService(c, "shop", "model-builder", 8080),
		trafficSlice(c, "model-builder"))
}

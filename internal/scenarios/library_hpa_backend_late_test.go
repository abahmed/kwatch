package scenarios

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/incident"
)

// hpaBackendLateScenarios are callers with an autoscaler that are
// paged on their own before the Service they wait for is found to be
// why.
func hpaBackendLateScenarios() []scenario {
	return []scenario{hpaCallerBackendFoundLate()}
}

// hpaCallerBackendFoundLate: the init container of both replicas of
// a routed Deployment, api, retries a download and fails, and its
// autoscaler cannot read metrics from pods that are never ready. The
// address comes from a Secret, so nothing ties api to the builder
// Service until the crash log names its address, after api was paged
// on its own. Then api's failures are the builder's, and so is the
// autoscaler's, which only fails because api has no ready pod: one
// incident is left, and the caller's page does not stay open beside
// it.
func hpaCallerBackendFoundLate() scenario {
	return scenario{
		expect: expectation{
			Name: "hpa-caller-backend-found-late",
			Description: "A routed Deployment with an HPA fails in " +
				"init, paged on its own; its crash log then names " +
				"the address of a Service whose pod cannot pull its " +
				"image. The HPA follows the Deployment's failures " +
				"to the Service's Deployment: one incident is left.",
			Root:        "deployment/shop/builder",
			RevisesRoot: true,
			Tier:        "page", MaxMessages: 6, MaxPages: 2, Alone: true,
			MustNotBlame: []string{"node//n1", "node//n2",
				"service/shop/builder",
				"horizontalpodautoscaler/shop/api"},
			Tail: duration(10 * time.Minute),
		},
		build: buildHPABackendLate,
	}
}

// secretFetchLoop is fetchLoop with the address read from a Secret:
// the template does not name the Service it calls.
const secretFetchLoop = "for i in $(seq 1 30); do\n" +
	"  wget -q -T 20 -O /models/model.bin " +
	"http://$MODEL_HOST/api/v1/model/download && exit 0\n" +
	"  echo \"attempt $i failed, retrying in 10s\"; sleep 10\n" +
	"done\n" +
	"echo \"could not fetch model\"; exit 1\n"

func buildHPABackendLate(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "api", "registry.example.com/api:6", 2)
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.InitContainers = []corev1.Container{{
			Name: "fetch-model", Image: "busybox:1.36",
			Command: []string{"sh", "-c"},
			Args:    []string{secretFetchLoop},
			Env: []corev1.EnvVar{configSecretEnv("MODEL_HOST",
				c.n("model-source"), "host")},
		}}
	})
	w.setReady(0)
	c.list(w.objects())
	b := builderUnpullable(c)
	born := createdAt(c.start.Add(-4 * time.Hour))
	pods := []*corev1.Pod{
		w.pod(0, "n1", born, initRun("", 24, 0)),
		w.pod(1, "n2", born, initRun("", 24, 0))}
	c.list(pods[0], pods[1], clusterService(c, "shop", "api", 8080),
		trafficUnreadySlice(c, "api", pods...),
		trafficIngress(c, "api", ""), unreadyMetricsHPA(c),
		configSecret(c, "shop", "model-source", "host"))
	pulls := &pullRetry{c: c, b: b, next: c.now.Add(4 * time.Minute)}
	// The crash-log round finds nothing to read for a quarter of an
	// hour: api is paged on its own meanwhile.
	for restarts := int32(25); c.now.Before(c.start.Add(15 * time.Minute)); {
		hpaLateTurn(c, w, pulls, restarts, nil)
		restarts++
	}
	for restarts := int32(27); c.now.Before(c.start.Add(time.Hour)); {
		hpaLateTurn(c, w, pulls, restarts, pods)
		restarts++
	}
}

// hpaLateTurn is fetchTurn; the crash log is read only when logged
// lists the pods.
func hpaLateTurn(
	c *cluster, w *workload, pulls waiter, restarts int32,
	logged []*corev1.Pod,
) {
	born := createdAt(c.start.Add(-4 * time.Hour))
	nodes := []string{"n1", "n2"}
	for i, node := range nodes {
		c.update(w.pod(i, node, born, initRun("", restarts, 5*time.Minute)))
	}
	pulls.wait(20 * time.Second)
	if len(logged) > 0 {
		fetchLogRead(c, logged)
	}
	pulls.wait(10 * time.Second)
	for i, node := range nodes {
		c.update(w.pod(i, node, born, initCrashLoop("", restarts)))
	}
	pulls.wait(5 * time.Minute)
	for i, node := range nodes {
		c.update(w.pod(i, node, born, initRun("", restarts, 0)))
	}
	pulls.wait(time.Minute)
}

// unreadyMetricsHPA is api's autoscaler, unable to read metrics from
// pods that have not been ready for an hour.
func unreadyMetricsHPA(c *cluster) *autoscalingv2.HorizontalPodAutoscaler {
	hpa := clusterHPA(c, "shop", "api", "False",
		"FailedGetResourceMetric", unreadyPodsMetrics)
	since := metav1.NewTime(c.now.Add(-time.Hour))
	for i := range hpa.Status.Conditions {
		hpa.Status.Conditions[i].LastTransitionTime = since
	}
	return hpa
}

// Once api's failures are found to be the builder's, one incident is
// left: it holds the autoscaler's failure too, and api's own incident
// closed as moved with nothing told about it afterwards, no second
// page for the metrics api cannot read.
func TestCallerHPAFollowsItsBackendFoundLate(t *testing.T) {
	result := replayNamed(t, "hpa-caller-backend-found-late")
	api := "deployment/shop/api"
	var live []incident.Incident
	moved := ""
	for _, p := range result.Incidents {
		if p.State != incident.Resolved {
			live = append(live, p)
		}
		if p.Root.String() == api {
			moved = p.SupersededBy
		}
	}
	require.Len(t, live, 1, describeDecisions(result))
	assert.Equal(t, "deployment/shop/builder", live[0].Root.String())
	assert.Equal(t, live[0].ID, moved, "api's incident closed as moved")
	hpa := false
	for key := range live[0].Members {
		hpa = hpa || key.Entity.String() == "horizontalpodautoscaler/shop/api"
	}
	assert.True(t, hpa, "the autoscaler's failure follows api's")
	closed := false
	for i, d := range result.Decisions {
		if d.Incident.Root.String() != api {
			continue
		}
		assert.False(t, closed, "told after its close at %s: %s",
			result.Times[i].Format("15:04"), d.Reason)
		closed = d.Reason == incident.ReasonSuperseded
	}
	assert.True(t, closed, "api's incident never closed as moved")
}

package scenarios

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
)

// chronicPoolNodes lists the nodes of latePool and of a healthy pool.
func chronicPoolNodes(c *cluster) {
	c.list(latePoolNode(c, "n1", "zone-a"), latePoolNode(c, "n2", "zone-b"),
		latePoolNode(c, "n3", "zone-c"))
	other := c.node("n4", "zone-a")
	other.Labels["karpenter.sh/nodepool"] = "np2"
	c.list(other)
}

// chronicWorkload is service-a, never ready since began: the cluster
// says so in its Available condition.
func chronicWorkload(c *cluster, began time.Time) *workload {
	w := c.deployment("web", "service-a", "registry.example.com/a:1", 1)
	w.setReady(0)
	w.deployment.Status.Conditions = []appsv1.DeploymentCondition{{
		Type: appsv1.DeploymentAvailable, Status: corev1.ConditionFalse,
		Reason:             "MinimumReplicasUnavailable",
		LastTransitionTime: metav1.NewTime(began),
	}}
	return w
}

// unreadyRun keeps replica i of w on node unready for d, a probe
// failure a minute.
func unreadyRun(c *cluster, w *workload, i int, node string,
	born time.Time, d time.Duration, count *int32) {
	for end := c.now.Add(d); c.now.Before(end); c.after(time.Minute) {
		*count++
		pod := w.pod(i, node, notReadySince(born))
		pod.CreationTimestamp = metav1.NewTime(born)
		c.update(pod)
		ev := c.warningEvent(pod, "Pod", "Unhealthy", "Readiness probe "+
			"failed: HTTP probe failed with statuscode: 500", "kubelet",
			*count)
		ev.InvolvedObject.FieldPath = "spec.containers{app}"
		c.warn(ev)
	}
}

// A workload never ready for two hours, told about, keeps its own
// incident across a restart of kwatch after which its pod is recreated
// on a node of a pool that runs out of pod addresses minutes later.
// Its findings start afresh after the restart, but its Deployment's
// Available condition dates the failure: the pool, which began after
// it, does not take it over, and it is not announced again.
func TestPoolAfterRestartDoesNotTakeOverOldFailure(t *testing.T) {
	store := newPersistingStore()
	c := newCluster(scenarioStart, "")
	chronicPoolNodes(c)
	began := c.now.Add(time.Minute)
	w := chronicWorkload(c, began)
	c.list(w.objects())
	var count int32
	unreadyRun(c, w, 0, "n1", began, 2*time.Hour, &count)
	log := c.log()
	first := restartReplay(t, log, store, replay.Options{
		SyncAt: log.Start, Tail: 5 * time.Minute})
	told := announcedIDs(first)
	require.Len(t, told, 1, describeDecisions(first))

	restartAt := first.End.Add(restartGap)
	again := newCluster(scenarioStart, "")
	again.now = restartAt
	chronicPoolNodes(again)
	w.c = again
	again.list(w.objects())
	born := restartAt.Add(-time.Minute)
	unreadyRun(again, w, 1, "n2", born, 3*time.Minute, &count)
	pool := chronicPoolOutage(again, w, born, &count)
	chronicPoolRecovers(again, w, pool, born, &count)
	log = again.log()
	log.Start = restartAt.UTC()
	second := restartReplay(t, log, store, replay.Options{
		SyncAt: restartAt, Tail: 10 * time.Minute})
	assertKeepsOwnIncident(t, second, told)
}

// assertKeepsOwnIncident checks that service-a's failures stay with
// the incident told before the restart: none joins another incident,
// that incident keeps its root and is not closed into another one,
// and nothing about service-a is announced as new.
func assertKeepsOwnIncident(
	t *testing.T, result replay.Result, told map[string]bool,
) {
	t.Helper()
	root := "deployment/web/service-a"
	for _, p := range result.Incidents {
		if told[p.ID] {
			assert.Equal(t, root, p.Root.String())
			assert.Empty(t, p.SupersededBy, "closed into another")
			continue
		}
		for key := range p.Members {
			assert.False(t, strings.HasPrefix(key.Entity.Name,
				"service-a"), "%s joined %s", key.Entity, p.Root)
		}
	}
	for _, d := range result.Decisions {
		if d.Action == incident.Announce {
			assert.NotEqual(t, root, d.Incident.Root.String(),
				describeDecisions(result))
		}
	}
}

// chronicPoolOutage: n2 and n3 run out of pod addresses for 16 minutes;
// new pods of three workloads cannot start while service-a stays unready.
func chronicPoolOutage(c *cluster, w *workload, born time.Time,
	count *int32) []*workload {
	var works []*workload
	for _, name := range []string{"api-service", "report", "job-runner"} {
		x := c.deployment("web", name, "registry.example.com/"+name+":1", 2)
		x.setReady(0)
		c.create(x.objects())
		works = append(works, x)
	}
	created := c.now
	for round := range 8 {
		for _, x := range works {
			for j, node := range []string{"n2", "n3"} {
				pod := x.pod(j, node, startedNow, waiting(
					"ContainerCreating", ""))
				pod.CreationTimestamp = metav1.NewTime(created)
				c.update(pod)
				event := c.warningEvent(pod, "Pod",
					"FailedCreatePodSandBox", ipExhaustedMessage,
					"kubelet", int32(round+1))
				event.InvolvedObject.UID = pod.UID
				c.warn(event)
			}
		}
		unreadyRun(c, w, 1, "n2", born, 2*time.Minute, count)
	}
	return works
}

// chronicPoolRecovers: the pods of the pool outage start and become
// ready; service-a stays unready for another hour.
func chronicPoolRecovers(c *cluster, w *workload, works []*workload,
	born time.Time, count *int32) {
	for _, x := range works {
		for j, node := range []string{"n2", "n3"} {
			c.update(x.pod(j, node))
		}
		x.setReady(2)
		c.update(x.objects())
	}
	unreadyRun(c, w, 1, "n2", born, 30*time.Minute, count)
}

package scenarios

import (
	"context"
	"fmt"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/replay"
)

// Four one-replica workloads pull from one registry that does not
// resolve, and each pod also reported a FailedMount for its service
// account token while it started, as pods do on a fresh node. The
// registry is the root of the pulls, not each workload.
func TestSharedUnresolvableRegistryBesideTransientMountFailures(t *testing.T) {
	const host = "registry.kwatch-e2e.invalid"
	c := newCluster(time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC), "")
	c.list(c.node("n1", "zone-a"))
	var workloads []*workload
	for i := range 4 {
		w := c.deployment("shop", fmt.Sprintf("service-%d", i),
			fmt.Sprintf("%s/team/service-%d:1", host, i), 1)
		c.list(w.objects())
		workloads = append(workloads, w)
	}
	for attempt := range 8 {
		for _, w := range workloads {
			image := w.deployment.Spec.Template.Spec.Containers[0].Image
			detail := "failed to pull and unpack image \"" + image +
				"\": failed to resolve reference \"" + image + "\": " +
				"failed to do request: Head \"https://" + host +
				"/v2/team/x/manifests/1\": dial tcp: lookup " + host +
				" on 172.18.0.1:53: no such host"
			state := waiting("ErrImagePull", detail)
			if attempt%2 == 1 {
				state = waiting("ImagePullBackOff",
					"Back-off pulling image \""+image+"\"")
			}
			pod := w.pod(0, "n1", startedNow, state)
			c.update(pod)
			if attempt == 0 {
				c.warn(c.warningEvent(pod, "Pod", "FailedMount",
					"MountVolume.SetUp failed for volume "+
						"\"kube-api-access-x\" : failed to sync configmap "+
						"cache: timed out waiting for the condition",
					"kubelet", 1))
			}
			if attempt%2 == 0 {
				c.warn(c.warningEvent(pod, "Pod", "Failed",
					"Failed to pull image \""+image+"\": "+detail,
					"kubelet", int32(attempt/2+1)))
			}
			w.setReady(0)
			c.update(w.objects())
		}
		c.after(40 * time.Second)
	}

	for _, hidden := range [][]inventory.Kind{nil, {"secret"}} {
		checkSharedRegistryRoot(t, c.log(), hidden, host)
	}
}

func checkSharedRegistryRoot(
	t *testing.T, log replay.Log, hidden []inventory.Kind, host string,
) {
	t.Helper()
	opts := replay.Options{}
	result, err := replay.Run(context.Background(), log,
		withSync(newDependencies(hidden...), opts), opts)
	if err != nil {
		t.Fatal(err)
	}

	roots := map[string]bool{}
	for _, r := range reportedIncidents(result) {
		roots[r.Root] = true
	}
	if !roots["registry//"+host] || len(roots) != 1 {
		t.Fatalf("hidden %v: roots = %v, want only the registry", hidden, roots)
	}
	_ = corev1.PodRunning
}

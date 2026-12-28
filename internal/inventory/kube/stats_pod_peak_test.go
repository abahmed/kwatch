package kube

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The peak is the pod cgroup's own, less the file cache the pod still
// holds: a container's and the sandbox's samples, and a pod missing one
// of the two, are not read.
func TestPodPeaksReadThePodsOwnCgroup(t *testing.T) {
	var body strings.Builder
	sample := func(metric, container, name, pod, value string) {
		fmt.Fprintf(&body, "%s{container=%q,name=%q,namespace=\"a\","+
			"pod=%q} %s\n", metric, container, name, pod, value)
	}
	sample(cacheMetric, "", "", "x", "100")
	sample(peakMetric, "", "", "x", "900 1798452905509")
	sample(cacheMetric, "", "", "files", "800")
	sample(peakMetric, "", "", "files", "900")
	sample(peakMetric, "", "sandbox", "x", "7000")
	sample(peakMetric, "app", "run", "x", "8000")
	sample(peakMetric, "", "", "no-cache", "5")
	sample(cacheMetric, "", "", "no-peak", "5")
	sample(peakMetric, "", "", "no-peak", "0")
	sample(peakMetric, "", "", "", "5")
	want := map[inventory.EntityID]float64{
		inventory.CoreID(KindPod, "a", "x"):     800,
		inventory.CoreID(KindPod, "a", "files"): 100,
	}
	if got := podPeaks([]byte(body.String())); !maps.Equal(got, want) {
		t.Fatalf("peaks = %v, want %v", got, want)
	}
}

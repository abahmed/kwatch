package kube

import (
	"bufio"
	"bytes"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrPodMemoryPeak is on a pod: the most memory its containers held at
// once since the pod started, in bytes, less the file cache the pod
// still holds. The pod's own cgroup outlives its containers, so the
// value also covers a run that ended between two polls. File cache is
// left out because the kernel gives it back before it kills.
const AttrPodMemoryPeak = "memory.peak.pod.bytes"

// The two cAdvisor samples of a pod's cgroup the peak is made of.
const (
	peakMetric  = "container_memory_max_usage_bytes"
	cacheMetric = "container_memory_cache"
)

// podPeakObservations reads each pod's memory peak from cAdvisor.
func podPeakObservations(
	body []byte, now time.Time,
) []inventory.Observation {
	var out []inventory.Observation
	for pod, bytes := range podPeaks(body) {
		out = append(out, inventory.Observation{
			Kind: inventory.Observed, Source: throttleSource, At: now,
			Entity: pod, Attributes: map[string]inventory.Value{
				AttrPodMemoryPeak: inventory.Number(bytes),
			},
		})
	}
	return out
}

// podPeaks is the peak of each pod less its file cache. A pod without
// both samples, or whose kernel keeps no peak (a value of 0), is left out.
func podPeaks(body []byte) map[inventory.EntityID]float64 {
	peaks := map[inventory.EntityID]float64{}
	caches := map[inventory.EntityID]float64{}
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		line := scanner.Bytes()
		// The answer has many thousands of lines: only these two metrics
		// are worth parsing.
		if !bytes.HasPrefix(line, []byte(peakMetric+"{")) &&
			!bytes.HasPrefix(line, []byte(cacheMetric+"{")) {
			continue
		}
		name, labels, value, ok := metricLine(string(line))
		if !ok || !podCgroup(labels) {
			continue
		}
		pod := inventory.CoreID(KindPod, labels["namespace"], labels["pod"])
		if name == peakMetric {
			peaks[pod] = value
		} else {
			caches[pod] = value
		}
	}
	for pod, peak := range peaks {
		cache, ok := caches[pod]
		if !ok || peak <= cache {
			delete(peaks, pod)
			continue
		}
		peaks[pod] = peak - cache
	}
	return peaks
}

// podCgroup reports the labels of a pod's own cgroup. A container's has
// a container name, and the pod sandbox's has the runtime's name for it.
func podCgroup(labels map[string]string) bool {
	return labels["pod"] != "" && labels["container"] == "" &&
		strings.TrimSpace(labels["name"]) == ""
}

//go:build e2e

package harness

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

// MetricValue sums the samples of the named metric in a Prometheus text
// body whose labels include every given pair, written as key="value". ok
// is false when no sample matches.
func MetricValue(
	body []byte, name string, labels ...string,
) (value float64, ok bool) {
	for _, line := range strings.Split(string(body), "\n") {
		sample, matched := sampleValue(strings.TrimSpace(line), name, labels)
		if matched {
			value += sample
			ok = true
		}
	}
	return value, ok
}

func sampleValue(line, name string, labels []string) (float64, bool) {
	rest, found := strings.CutPrefix(line, name)
	if !found {
		return 0, false
	}
	set := ""
	switch {
	case strings.HasPrefix(rest, "{"):
		end := strings.Index(rest, "}")
		if end < 0 {
			return 0, false
		}
		set, rest = rest[1:end], rest[end+1:]
	case !strings.HasPrefix(rest, " "):
		// Another metric whose name starts with this one.
		return 0, false
	}
	pairs := strings.Split(set, ",")
	for _, label := range labels {
		if !slices.Contains(pairs, label) {
			return 0, false
		}
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return 0, false
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	return value, err == nil
}

// DegradedReasons returns the reasons in the "degraded" map of a /health
// answer, one per degraded component.
func DegradedReasons(body []byte) ([]string, error) {
	var health struct {
		Degraded map[string]string `json:"degraded"`
	}
	if err := json.Unmarshal(body, &health); err != nil {
		return nil, fmt.Errorf("decode /health: %w", err)
	}
	reasons := make([]string, 0, len(health.Degraded))
	for _, reason := range health.Degraded {
		reasons = append(reasons, reason)
	}
	slices.Sort(reasons)
	return reasons, nil
}

// RoleLabelProblem says what is wrong with the role labels of the running
// replicas, or returns "" when exactly the Lease holder carries
// label=leader and every other one label=standby.
func RoleLabelProblem(pods []corev1.Pod, holder, label string) string {
	leaders := 0
	for i := range pods {
		pod := &pods[i]
		if pod.DeletionTimestamp != nil ||
			pod.Status.Phase != corev1.PodRunning {
			continue
		}
		want := "standby"
		if pod.Name == holder {
			want = "leader"
			leaders++
		}
		if got := pod.Labels[label]; got != want {
			return fmt.Sprintf("pod %s has %s=%q, want %q",
				pod.Name, label, got, want)
		}
	}
	if leaders != 1 {
		return fmt.Sprintf("Lease holder %s is not a running replica", holder)
	}
	return ""
}

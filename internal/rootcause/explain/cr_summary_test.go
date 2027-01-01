package explain

import "testing"

// An operator that waits for a workload it owns says so in its
// condition; a condition that names a workload for any other reason, or
// one that is ready, says nothing about it.
func TestWorkloadWaitWordsReadAWaitForAnOwnedWorkload(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{"Exceeded timeout of 300000ms while waiting for StatefulSet " +
			"resource events-kafka in namespace data to be ready", true},
		{"Deployment api-gateway is not available", true},
		{"statefulset db-a: replicas unavailable", true},
		{"waiting for DaemonSet node-agent to become ready", true},
		{"Deployment api-gateway is ready", false},
		{"failed to update StatefulSet events-kafka: spec is invalid",
			false},
		{"broker config log.retention.hours=-5 is invalid", false},
	}
	for _, tt := range tests {
		if got := workloadWaitWords.MatchString(tt.text); got != tt.want {
			t.Errorf("%q: got %v, want %v", tt.text, got, tt.want)
		}
	}
}

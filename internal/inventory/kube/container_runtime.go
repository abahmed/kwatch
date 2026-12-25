package kube

import (
	"regexp"

	corev1 "k8s.io/api/core/v1"
)

// runtimeLayers are the layers of the container runtime that each put
// their own words before the error of the one below. They say nothing of
// what went wrong, and cost the room its message needs.
var runtimeLayers = regexp.MustCompile(
	`(?:failed to create containerd task: |failed to create shim task: |` +
		`failed to create task for container: |` +
		`OCI runtime create failed: |runc create failed: |` +
		`unable to start container process: |` +
		`error during container init: )+`)

// runtimeText is the message of a container state. Its errors wrap each
// other too, so a long one keeps both ends, as an event's does: a failed
// pull names its image three times before it says what failed.
func runtimeText(message string) string {
	return eventText(runtimeLayers.ReplaceAllString(message, ""))
}

// initKilled is the runtime's report of a container whose memory limit is
// too small for even the start of its program.
var initKilled = regexp.MustCompile(`container init was OOM-killed`)

// KilledAtInit reports a container message that says so.
func KilledAtInit(message string) bool {
	return initKilled.MatchString(message)
}

// ranSince reports a run with a start of its own. A container that could
// not start has none, and some runtimes report a time in 1970.
func ranSince(t *corev1.ContainerStateTerminated) bool {
	return t.StartedAt.Year() > 1970
}

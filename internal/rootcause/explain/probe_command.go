package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A probe that runs a command may call another Service to decide whether
// the pod is ready. The kubelet then repeats what the command printed, or
// the command itself when it took too long: the address in it is the one
// the command dialed.

// kubeletCalls start the kubelet's own HTTP, TCP and gRPC probe failures:
// the address in those is the pod's.
var kubeletCalls = []string{"get \"", "dial tcp", "http probe failed",
	"service unhealthy", "grpc"}

// probeCommandWords is what a failed probe command said, or "".
func probeCommandWords(text string) string {
	at := probeFailedWords.FindStringIndex(text)
	if at == nil {
		return ""
	}
	words := strings.TrimSpace(strings.TrimPrefix(text[at[1]:], ":"))
	lower := strings.ToLower(words)
	for _, start := range kubeletCalls {
		if strings.HasPrefix(lower, start) {
			return ""
		}
	}
	return words
}

// kubeletCall is the kubelet's own HTTP or TCP probe that got no answer,
// in lower-case text.
var kubeletCall = regexp.MustCompile(`probe failed: ` +
	`(?:get "[^"]*": |dial tcp )[^"]*?(?:awaiting headers\)|` +
	`deadline exceeded(?: \(client.timeout[^)]*\))?|refused|` +
	`reset by peer|i/o timeout|no route to host|unreachable|\beof\b)`)

// withoutKubeletCalls is text without the kubelet's own failed probes. A
// probe comes from the pod's node, which a NetworkPolicy never cuts off,
// so it says nothing about the calls the workload makes.
func withoutKubeletCalls(text string) string {
	return kubeletCall.ReplaceAllString(text, " ")
}

// probeCommandCall is the Service the failing probe command of the unit
// called, other than one the unit stands behind itself.
func (v *view) probeCommandCall(
	unit inventory.EntityID,
) (clusterCall, bool) {
	for _, f := range v.unitFindingsIn(unit, stalledFailures) {
		for _, e := range f.Evidence {
			words := probeCommandWords(e.Value)
			if words == "" {
				continue
			}
			call, ok := v.serviceIn(words, unit)
			if ok && !v.selected(call.service)[unit] {
				return call, true
			}
		}
	}
	return clusterCall{}, false
}

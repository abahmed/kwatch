//go:build e2e

package harness

import (
	"context"
	"fmt"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// joinPoll is how often WaitForJoined reads the log.
const joinPoll = 5 * time.Second

// WaitForJoined waits until Kwatch logs that the finding reason of entity
// joined the incident rooted at root, both as "kind/namespace/name". It is
// for a finding that only follows from what the incident's message says:
// Kwatch keeps it with the incident and sends nothing about it.
func (a *AuditReader) WaitForJoined(
	ctx context.Context, root, entity, reason string,
) error {
	want := []string{"finding added to incident",
		fmt.Sprintf("root=%q", root), fmt.Sprintf("entity=%q", entity),
		fmt.Sprintf("reason=%q", reason)}
	ticker := time.NewTicker(joinPoll)
	defer ticker.Stop()
	for {
		if a.logged(ctx, want) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s of %s never joined the incident of %s: %w",
				reason, entity, root, ctx.Err())
		case <-ticker.C:
		}
	}
}

// logged reports a Kwatch pod whose log has a line with every one of parts.
func (a *AuditReader) logged(ctx context.Context, parts []string) bool {
	pods, err := a.environment.Client.CoreV1().Pods(
		a.environment.Config.KwatchNamespace,
	).List(ctx, metav1.ListOptions{LabelSelector: "app=kwatch"})
	if err != nil {
		return false
	}
	for _, pod := range pods.Items {
		output, err := a.logs(ctx, pod.Name)
		if err == nil && hasLine(string(output), parts) {
			return true
		}
	}
	return false
}

// hasLine reports a line of output that holds every one of parts.
func hasLine(output string, parts []string) bool {
	for line := range strings.Lines(output) {
		all := true
		for _, part := range parts {
			all = all && strings.Contains(line, part)
		}
		if all {
			return true
		}
	}
	return false
}

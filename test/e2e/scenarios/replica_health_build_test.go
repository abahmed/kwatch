//go:build e2e

package scenarios

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"k8s.io/apimachinery/pkg/util/wait"

	"github.com/abahmed/kwatch/test/e2e/harness"
)

const (
	// standbyMissingAfter is how long a leader without a synced standby
	// waits before it reports standby_missing, plus its report round.
	standbyMissingAfter  = time.Minute + 5*time.Second
	reasonStandbyMissing = "standby_missing"
	// reasonRoleLabelRemoved lasts one relabel round: the leader reports
	// it when a label it wrote is gone, writes the label again, and the
	// next round clears it.
	reasonRoleLabelRemoved = "role_label_removed"
	syncedStandbysMetric   = "kwatch_standbys_synced"
	expectedStandbysMetric = "kwatch_replicas_expected"
	repairsMetric          = "kwatch_replica_repairs_total"
)

// healthReasons returns the degraded reasons the Lease holder reports on
// /health.
func (s *Scenario) healthReasons(ctx context.Context) ([]string, error) {
	body, _, err := s.Env.Health.Get(ctx, "/health")
	if err != nil {
		return nil, err
	}
	return harness.DegradedReasons(body)
}

// ExpectNoHealthReason checks that the Lease holder does not report
// reason on /health now.
func (s *Scenario) ExpectNoHealthReason(reason string) {
	s.T.Helper()
	reasons, err := s.healthReasons(s.Ctx)
	s.Must(err)
	if slices.Contains(reasons, reason) {
		s.T.Fatalf("/health reports %s", reason)
	}
}

// ExpectHealthReason waits until the Lease holder reports reason on
// /health. It polls often, as some reasons last only one round.
func (s *Scenario) ExpectHealthReason(reason string, timeout time.Duration) {
	s.T.Helper()
	var last []string
	err := wait.PollUntilContextTimeout(s.Ctx, 2*time.Second, timeout,
		true, func(ctx context.Context) (bool, error) {
			reasons, err := s.healthReasons(ctx)
			if err == nil {
				last = reasons
			}
			return slices.Contains(reasons, reason), nil
		})
	if err != nil {
		s.T.Fatalf("/health never reported %s (last %v): %v",
			reason, last, err)
	}
}

// ExpectNoHealthReasonFor checks for the whole of d that the Lease holder
// never reports reason on /health. It proves a reason that would appear
// only after a delay stays away.
func (s *Scenario) ExpectNoHealthReasonFor(reason string, d time.Duration) {
	s.T.Helper()
	ctx, cancel := context.WithTimeout(s.Ctx, d)
	defer cancel()
	err := wait.PollUntilContextCancel(ctx, 10*time.Second, true,
		func(ctx context.Context) (bool, error) {
			reasons, err := s.healthReasons(ctx)
			if err == nil && slices.Contains(reasons, reason) {
				return true, fmt.Errorf("/health reports %s", reason)
			}
			return false, nil
		})
	if errors.Is(err, context.DeadlineExceeded) && s.Ctx.Err() == nil {
		return
	}
	s.T.Fatal(err)
}

// metric reads one metric from the Lease holder's /metrics.
func (s *Scenario) metric(
	ctx context.Context, name string, labels ...string,
) (float64, bool) {
	body, _, err := s.Env.Health.Get(ctx, "/metrics")
	if err != nil {
		return 0, false
	}
	return harness.MetricValue(body, name, labels...)
}

// waitForMetric waits until the Lease holder's metric passes want.
func (s *Scenario) waitForMetric(
	timeout time.Duration, want func(float64) bool,
	name string, labels ...string,
) {
	s.T.Helper()
	var last float64
	var found bool
	err := wait.PollUntilContextTimeout(s.Ctx, 5*time.Second, timeout,
		true, func(ctx context.Context) (bool, error) {
			last, found = s.metric(ctx, name, labels...)
			return found && want(last), nil
		})
	if err != nil {
		s.T.Fatalf("metric %s%v: found=%v value=%v: %v",
			name, labels, found, last, err)
	}
}

// ExpectStandbys waits until the leader counts expected standbys that
// should run beside it and synced standbys with the whole state.
func (s *Scenario) ExpectStandbys(expected, synced int) {
	s.T.Helper()
	s.waitForMetric(replicaWait, func(v float64) bool {
		return v == float64(expected)
	}, expectedStandbysMetric)
	s.waitForMetric(replicaWait, func(v float64) bool {
		return v == float64(synced)
	}, syncedStandbysMetric)
}

// ExpectRepairCounted waits until the leader counted a repair of action
// (disk_replaced or pod_force_deleted).
func (s *Scenario) ExpectRepairCounted(action string) {
	s.T.Helper()
	s.waitForMetric(slackTime, func(v float64) bool { return v >= 1 },
		repairsMetric, fmt.Sprintf("action=%q", action))
}

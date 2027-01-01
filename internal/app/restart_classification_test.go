package app

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
)

func TestClassifyRestartUsesPodAndNodeEvidence(t *testing.T) {
	oldPod, oldNode := os.Getenv("POD_NAME"), os.Getenv("NODE_NAME")
	t.Cleanup(func() {
		_ = os.Setenv("POD_NAME", oldPod)
		_ = os.Setenv("NODE_NAME", oldNode)
	})
	_ = os.Setenv("POD_NAME", "kwatch-new")
	_ = os.Setenv("NODE_NAME", "worker-a")
	previous := runtimeSession{
		SessionID: "previous", PodName: "kwatch-old",
		NodeName: "worker-a", StartedAt: time.Now(),
	}
	if got := classifyRestart(previous); got != "deployment_rollout" {
		t.Fatalf("classifyRestart() = %q", got)
	}
	previous.PodName = "kwatch-new"
	previous.NodeName = "worker-b"
	if got := classifyRestart(previous); got != "node_disruption" {
		t.Fatalf("classifyRestart() = %q", got)
	}
}

func TestClassifyRestartIgnoresCompletedSession(t *testing.T) {
	previous := runtimeSession{
		SessionID: "previous", EndedAt: time.Now(),
	}
	if got := classifyRestart(previous); got != "" {
		t.Fatalf("classifyRestart() = %q, want empty", got)
	}
}

func TestClassifyRestartUsesPersistedEndReason(t *testing.T) {
	previous := runtimeSession{
		SessionID: "previous", EndReason: "oom_killed",
	}
	if got := classifyRestart(previous); got != "oom_killed" {
		t.Fatalf("classifyRestart() = %q", got)
	}
}

func TestClassifyRestartUsesKubernetesEvidence(t *testing.T) {
	previous := runtimeSession{SessionID: "previous"}
	cases := []struct {
		name     string
		evidence restartEvidence
		want     string
	}{
		{name: "api", evidence: restartEvidence{APIUnavailable: true},
			want: "api_unavailable"},
		{name: "eviction", evidence: restartEvidence{PodReason: "Evicted"},
			want: "eviction"},
		{name: "node", evidence: restartEvidence{
			NodeObserved: true, NodeReason: "KubeletNotReady",
		}, want: "node_disruption"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := classifyWithEvidence(
				previous, testCase.evidence, "internal_failure",
			)
			if got != testCase.want {
				t.Fatalf("classifyWithEvidence() = %q, want %q", got,
					testCase.want)
			}
		})
	}
}

func TestStartupClaimKeyIsStable(t *testing.T) {
	first := startupClaimKey("v1", true, false, 0, "")
	second := startupClaimKey("v1", true, false, 0, "")
	if first != second {
		t.Fatalf("startup claim key is not stable: %q != %q", first, second)
	}
}

func TestNormalizeRestartReasonBoundsValues(t *testing.T) {
	if got := normalizeRestartReason("arbitrary"); got != "unknown" {
		t.Fatalf("normalizeRestartReason() = %q", got)
	}
}

type sessionStore struct {
	testStateStore
	session runtimeSession
}

func (s *sessionStore) GetRuntimeSession(
	context.Context,
) (runtimeSession, error) {
	return s.session, nil
}

func (s *sessionStore) SaveRuntimeSession(
	_ context.Context, value runtimeSession,
) error {
	s.session = value
	return nil
}

func TestStartupPersistsAndClosesRuntimeSession(t *testing.T) {
	now := time.Date(2026, 9, 23, 12, 0, 0, 0, time.UTC)
	store := &sessionStore{testStateStore: testStateStore{
		version: "dev",
	}}
	manager := newStartupManagerWithRuntime(
		store, config.RuntimeConfigFor(&config.Config{}),
		clock.RealClock{},
	)
	manager.now = func() time.Time { return now }
	if err := manager.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if store.session.SessionID == "" {
		t.Fatal("Start() did not persist a session")
	}
	manager.EndSession(context.Background(), "graceful_shutdown")
	if store.session.EndReason != "graceful_shutdown" ||
		store.session.EndedAt.IsZero() {
		t.Fatalf("session was not closed: %+v", store.session)
	}
}

// A rollout stops the old pod cleanly: the next start is a plain start,
// not "started again after an interrupted monitoring session".
func TestClassifyRestartTreatsGracefulShutdownAsClean(t *testing.T) {
	previous := runtimeSession{
		SessionID: "previous", EndedAt: time.Now(),
		EndReason: "graceful_shutdown",
	}
	if got := classifyRestart(previous); got != "" {
		t.Fatalf("classifyRestart() = %q, want a plain start", got)
	}
}

// The lead moving between pods of kwatch's StatefulSet is a handoff; a
// new version or configuration is still a rollout.
func TestClassifyRestartBetweenOrdinalsIsAHandoff(t *testing.T) {
	ended := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := runIdentity{Pod: "kwatch-1", Node: "worker-b", Version: "v2.1.0",
		Config: "c1", Set: "kwatch"}
	cases := map[string]struct {
		previous runtimeSession
		now      runIdentity
		want     string
	}{
		"planned handoff": {previous: runtimeSession{PodName: "kwatch-0",
			NodeName: "worker-a", Version: "v2.1.0", Config: "c1",
			EndedAt: ended, EndReason: "graceful_shutdown"},
			now: now, want: "leader_handoff"},
		"crashed leader": {previous: runtimeSession{PodName: "kwatch-0",
			NodeName: "worker-a"}, now: now, want: "leader_handoff"},
		"rolling update": {previous: runtimeSession{PodName: "kwatch-0",
			Version: "v2.0.0", EndedAt: ended,
			EndReason: "graceful_shutdown"}, now: now,
			want: "deployment_rollout"},
		"same pod again": {previous: runtimeSession{PodName: "kwatch-1",
			NodeName: "worker-b", Version: "v2.1.0", EndedAt: ended,
			EndReason: "graceful_shutdown"}, now: now},
		"another set": {previous: runtimeSession{PodName: "kwatch-db-0",
			NodeName: "worker-b", EndedAt: ended,
			EndReason: "graceful_shutdown"}, now: now,
			want: "deployment_rollout"},
		"from the legacy Deployment": {previous: runtimeSession{
			PodName: "kwatch-5d8f-abcde", NodeName: "worker-b",
			EndedAt: ended, EndReason: "graceful_shutdown"}, now: now,
			want: "deployment_rollout"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tc.previous.SessionID = "previous"
			if got := classifyRestartAt(tc.previous, tc.now); got != tc.want {
				t.Fatalf("classifyRestartAt() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEnvIdentityKnowsItsStatefulSet(t *testing.T) {
	t.Setenv("POD_NAME", "kwatch-2")
	t.Setenv(podIndexEnv, "2")
	assert.Equal(t, "kwatch", envIdentity("").Set)
	t.Setenv(podIndexEnv, "")
	t.Setenv(podRevisionEnv, "")
	assert.Empty(t, envIdentity("").Set, "the legacy seat")
	require.NoError(t, os.Unsetenv(podIndexEnv))
	require.NoError(t, os.Unsetenv(podRevisionEnv))
	assert.Empty(t, envIdentity("").Set, "a v2.0 pod")
}

package kube

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// refusingKubelet serves a certificate kwatch cannot verify on every
// node but good, whose summary is empty.
type refusingKubelet struct{ good string }

func (k refusingKubelet) Open(
	_ context.Context, node, _ string,
) (io.ReadCloser, error) {
	if node == k.good {
		return io.NopCloser(strings.NewReader("{}")), nil
	}
	return nil, &tls.CertificateVerificationError{
		Err: errors.New("unknown authority")}
}

// polls is enough rounds for a failing kubelet to count.
const polls = 3

func pollPastTheFirstFailures(p *StatsPoller) {
	for range polls {
		p.poll(context.Background())
	}
}

const podMetricsJSON = `[
{"metadata":{"name":"a","namespace":"shop"},
"timestamp":"2026-12-24T10:00:00Z",
"containers":[{"name":"app","usage":{"cpu":"250m","memory":"64Mi"}}]},
{"metadata":{"name":"b","namespace":"shop"},
"timestamp":"2026-12-24T10:00:00Z",
"containers":[{"name":"app","usage":{"cpu":"1","memory":"1Gi"}}]},
{"metadata":{"name":"old","namespace":"shop"},
"timestamp":"2026-12-24T09:00:00Z",
"containers":[{"name":"app","usage":{"cpu":"1","memory":"1Gi"}}]}]`

func TestUsageComesFromTheMetricsAPIForUnreadKubelets(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 30, 0, time.UTC)
	var pods []PodUsage
	if err := json.Unmarshal([]byte(podMetricsJSON), &pods); err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]inventory.Value{}
	var round StatsRound
	asked := 0
	p := NewStatsPoller(StatsConfig{
		Kubelet: refusingKubelet{good: "n2"},
		Now:     func() time.Time { return now },
		Submit: func(_ context.Context, all ...inventory.Observation) {
			for _, o := range all {
				if o.Source == StatsSource && o.Entity.Kind == KindContainer {
					got[o.Entity.Name] = o.Attributes
				}
			}
		},
		Nodes: func() []inventory.EntityID {
			return []inventory.EntityID{
				inventory.CoreID(KindNode, "", "n1"),
				inventory.CoreID(KindNode, "", "n2")}
		},
		PodNode: func(pod inventory.EntityID) string {
			return map[string]string{"a": "n1", "b": "n2",
				"old": "n1"}[pod.Name]
		},
		PodUsage: func(context.Context) ([]PodUsage, error) {
			asked++
			return pods, nil
		},
		Report: func(r StatsRound) { round = r },
	})
	pollPastTheFirstFailures(p)
	if asked != polls || len(got) != 1 {
		t.Fatalf("asked %d times, usage of %v; want only a's", asked, got)
	}
	for _, attrs := range got {
		if cpu := attrs[AttrCPUUsageMilli]; cpu != inventory.Number(250) {
			t.Errorf("cpu = %v", cpu)
		}
		if m := attrs[AttrMemoryWorking]; m != inventory.Number(64<<20) {
			t.Errorf("memory = %v", m)
		}
	}
	if round.Reason != StatsReasonPartial {
		t.Errorf("reason = %q", round.Reason)
	}
}

// The metrics API is not asked while every kubelet answers, and with no
// kubelet readable the round says where the numbers come from.
func TestTheMetricsAPIIsOnlyAFallback(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 30, 0, time.UTC)
	for _, tc := range []struct {
		good, want string
		fail       error
		asked      int
	}{
		{good: "n1"},
		{want: StatsReasonMetricsAPI, asked: 1},
		{want: StatsReasonCertificate, asked: 1, fail: errors.New("404")},
	} {
		asked := 0
		var round StatsRound
		p := NewStatsPoller(StatsConfig{
			Kubelet: refusingKubelet{good: tc.good},
			Now:     func() time.Time { return now },
			Submit:  func(context.Context, ...inventory.Observation) {},
			Nodes: func() []inventory.EntityID {
				return []inventory.EntityID{
					inventory.CoreID(KindNode, "", "n1")}
			},
			PodNode: func(inventory.EntityID) string { return "n1" },
			PodUsage: func(context.Context) ([]PodUsage, error) {
				asked++
				var pods []PodUsage
				_ = json.Unmarshal([]byte(podMetricsJSON), &pods)
				return pods, tc.fail
			},
			Report: func(r StatsRound) { round = r },
		})
		pollPastTheFirstFailures(p)
		if asked != tc.asked*polls || round.Reason != tc.want {
			t.Errorf("good %q: asked %d, reason %q", tc.good, asked,
				round.Reason)
		}
	}
}

package explain

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// configuredCallers is timedOutCallers whose Service has a selector and
// whose pods have the cache in their configuration, so a policy can be
// seen to stop the call.
func configuredCallers(f *fixture) []inventory.EntityID {
	api := timedOutCallers(f)
	f.apply(inventory.Observation{Kind: inventory.Observed,
		Entity: inventory.CoreID(kube.KindService, "shop", "redis"),
		Attributes: map[string]inventory.Value{
			kube.AttrSelector: inventory.Text("app=redis"),
			kube.AttrPorts:    inventory.Text("6379/TCP->6379")}})
	for i := range 2 {
		f.apply(inventory.Observation{Kind: inventory.Observed,
			Entity: inventory.CoreID(kube.KindPod, "shop",
				fmt.Sprintf("redis-1-%d", i)),
			Attributes: map[string]inventory.Value{
				kube.AttrLabels: inventory.Text("app=redis")}})
	}
	for _, pod := range api {
		f.apply(inventory.Observation{Kind: inventory.Observed,
			Entity: pod, Attributes: map[string]inventory.Value{
				kube.AttrServiceCalls: inventory.Text("shop/redis:6379")}})
	}
	return api
}

func TestPolicyDoubtIsAPolicyThatStopsTheCallWithNoChange(t *testing.T) {
	cases := []struct {
		name   string
		policy bool
		change bool
		hidden bool
		want   []string
	}{
		{"no policy", false, false, false, nil},
		{"policy changed in the window", true, true, false, nil},
		{"policy with no recorded change", true, false, false,
			[]string{"network policies in shop"}},
		{"policy kind unreadable", false, false, true,
			[]string{"network policies"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			api := configuredCallers(f)
			if tc.policy {
				policy := addPolicy(f, "shop", "deny-all", denyEgress)
				if tc.change {
					f.change(policy, 1)
				}
			}
			s := f.snapshot()
			if tc.hidden {
				s.Verifiable = func(k inventory.Kind) bool {
					return k != kube.KindNetworkPolicy
				}
			}
			got := newView(s).policyDoubt(containerOf(api[0]))
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestADoubtedPolicyHoldsBackTheBackendAndItsSaturation(t *testing.T) {
	cases := []struct {
		name   string
		policy bool
		hidden bool
		blamed bool
	}{
		{"nothing in doubt", false, false, true},
		{"a policy kwatch has no change of", true, false, false},
		{"policies unreadable", false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			api := configuredCallers(f)
			noteMetric(f, kube.SignalThrottle, kube.MetricSaturated,
				0.7, 0.02)
			if tc.policy {
				addPolicy(f, "shop", "deny-all", denyEgress)
			}
			s := f.snapshot()
			if tc.hidden {
				s.Verifiable = func(k inventory.Kind) bool {
					return k != kube.KindNetworkPolicy
				}
			}
			c, ok := Explain(s).CauseOf(containerOf(api[0]))
			blamed := ok && c.Root.Name == "redis"
			assert.Equal(t, tc.blamed, blamed, "cause: %+v", c)
		})
	}
}

func TestADoubtedPolicyHoldsBackWhatTheLogNames(t *testing.T) {
	cases := []struct {
		name   string
		policy bool
		hidden bool
		stated bool
	}{
		{"nothing in doubt", false, false, true},
		{"a policy kwatch has no change of", true, false, false},
		{"policies unreadable", false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			api := configuredCallers(f)
			if tc.policy {
				addPolicy(f, "shop", "deny-all", denyEgress)
			}
			s := f.snapshot()
			if tc.hidden {
				s.Verifiable = func(k inventory.Kind) bool {
					return k != kube.KindNetworkPolicy
				}
			}
			c, ok := Explain(s).CauseOf(containerOf(api[0]))
			stated := ok && c.Row == DependencyLogRow
			assert.Equal(t, tc.stated, stated, "cause: %+v", c)
		})
	}
}

// A saturated signal is never put above a doubt about the policies: the
// candidate carries no metrics contribution at all.
func TestSaturationAddsNothingWhileAPolicyIsInDoubt(t *testing.T) {
	f := newFixture(t)
	configuredCallers(f)
	noteMetric(f, kube.SignalThrottle, kube.MetricSaturated, 0.7, 0.02)
	addPolicy(f, "shop", "deny-all", denyEgress)
	s := f.snapshot()
	v := newView(s)
	found := false
	for _, sc := range v.rank(v.candidates(failures(s.Findings))) {
		if sc.c.id.Name != "redis" {
			continue
		}
		found = true
		for _, c := range sc.contributions {
			assert.NotEqual(t, "metrics", c.Scorer, "contribution %+v", c)
		}
	}
	assert.True(t, found, "the backend is a candidate")
}

package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestClusterDNSNamesTheResolverItWaitsFor(t *testing.T) {
	number, words := inventory.Number, inventory.Text
	for name, tc := range map[string]struct {
		attrs map[string]inventory.Value
		want  []string
	}{
		"slow for its resolver": {map[string]inventory.Value{
			kube.AttrDNSRequestRate:    number(20),
			kube.AttrDNSAnswerMillis:   number(1240),
			kube.AttrDNSUpstreamSlow:   words("10.0.0.2:53"),
			kube.AttrDNSUpstreamMillis: number(2130)},
			[]string{"Cluster DNS takes 1.2s to answer on average; the " +
				"resolver it forwards to, 10.0.0.2:53, takes 2.1s"}},
		"slow by itself": {map[string]inventory.Value{
			kube.AttrDNSRequestRate:    number(20),
			kube.AttrDNSAnswerMillis:   number(640),
			kube.AttrDNSUpstreamSlow:   words("10.0.0.2:53"),
			kube.AttrDNSUpstreamMillis: number(12)},
			[]string{"Cluster DNS takes 640ms to answer on average"}},
		"fast": {map[string]inventory.Value{
			kube.AttrDNSRequestRate:  number(20),
			kube.AttrDNSAnswerMillis: number(3)}, nil},
		"nobody asks": {map[string]inventory.Value{
			kube.AttrDNSRequestRate:  number(0.1),
			kube.AttrDNSAnswerMillis: number(900)}, nil},
		"its resolver is down": {map[string]inventory.Value{
			kube.AttrDNSRequestRate:  number(20),
			kube.AttrDNSServfailRate: number(10),
			kube.AttrDNSUpstreamDown: words("10.0.0.2:53,10.0.0.3:53")},
			[]string{"Cluster DNS fails 50% of lookups with SERVFAIL; it " +
				"gets no answer from the resolvers 10.0.0.2:53 and " +
				"10.0.0.3:53 it forwards to"}},
		"one failed check and no failed lookup": {map[string]inventory.Value{
			kube.AttrDNSRequestRate:  number(20),
			kube.AttrDNSServfailRate: number(0),
			kube.AttrDNSUpstreamDown: words("10.0.0.2:53")}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel()
			tc.attrs[kube.AttrHealthy] = inventory.Bool(true)
			put(m, kube.ClusterDNS, t0.Add(-10*time.Minute), tc.attrs)
			var got []string
			for _, f := range (ClusterService{}).Detect(
				testDetectorContext(m, t0), entityOf(m, kube.ClusterDNS)) {
				got = append(got, f.Summary)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

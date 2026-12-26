package explain

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// lookupStorm is n workloads in namespaces of their own, each configured
// to call a Service that does not exist and failing to look it up,
// beside a cluster DNS that runs well and system pods.
func lookupStorm(f *fixture, n int) {
	f.add(dnsService)
	wireDNSServers(f, dnsService)
	f.workload("kube-system", "system", 40)
	for i := range n {
		ns := fmt.Sprintf("team-%d", i)
		pod := f.workload(ns, "api", 1)[0]
		f.set(pod, map[string]inventory.Value{
			kube.AttrServiceCalls: inventory.Text(ns + "/dbb:5432")})
		text := "could not translate host name \"dbb\" to address: " +
			"Name or service not known"
		f.failError(containerOf(pod), detection.ModeCrashLoop, text)
		f.failError(pod, detection.ModeNotReady, text)
	}
}

// Every failure asks about the cluster DNS, and its servers are looked up
// once for all of them. Looked up for each, 280 failures at once took
// longer than the pipeline may go without a step, and kwatch restarted
// again and again while the cluster was at its worst.
func TestManyFailuresReadTheDNSNamespaceOnce(t *testing.T) {
	reads := func(n int) int {
		f := newFixture(t)
		lookupStorm(f, n)
		s := f.snapshot()
		reader := &namespaceReader{Reader: s.Model}
		s.Model = reader
		Explain(s)
		return reader.system
	}

	few, many := reads(5), reads(60)

	assert.Equal(t, few, many,
		"reads of kube-system grow with the number of failures")
}

// namespaceReader counts the pod listings of kube-system.
type namespaceReader struct {
	inventory.Reader
	system int
}

func (r *namespaceReader) EntitiesIn(
	kind inventory.Kind, namespace string,
) []inventory.EntityID {
	if kind == kube.KindPod && namespace == "kube-system" {
		r.system++
	}
	return r.Reader.EntitiesIn(kind, namespace)
}

func BenchmarkExplainManyLookupFailures(b *testing.B) {
	for _, n := range []int{50, 100, 200, 400} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			f := newFixture(&testing.T{})
			lookupStorm(f, n)
			for b.Loop() {
				Explain(f.snapshot())
			}
		})
	}
}

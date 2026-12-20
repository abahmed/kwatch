package scenarios

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// BenchmarkScaleProfile replays the profile once and reports its
// numbers as benchmark metrics: look CPU p50 and p99, live heap,
// allocations per observation and the model's size. KWATCH_SCALE_PROFILE
// =large measures the 5,000-node cluster. b.N is ignored: one replay is
// the measurement.
func BenchmarkScaleProfile(b *testing.B) {
	b.StopTimer()
	m := runScale(b, activeScaleProfile())
	m.report(b)
	b.ReportMetric(float64(percentile(m.churnLooks, 0.5))/1e6, "p50-ms/look")
	b.ReportMetric(float64(percentile(m.churnLooks, 0.99))/1e6,
		"p99-ms/look")
	b.ReportMetric(m.heapMiB, "heap-MiB")
	b.ReportMetric(m.inuseMiB, "inuse-MiB")
	b.ReportMetric(m.mallocs, "allocs/obs")
	b.ReportMetric(m.bytes, "bytes/obs")
	b.ReportMetric(float64(m.model.Entities), "entities")
}

// scaleImageNode is a node as the kubelet reports it: fifty images,
// the kubelet's default --node-status-max-images.
func scaleImageNode(i int) *corev1.Node {
	node := newCluster(scaleStart, "").node(fmt.Sprintf("n%d", i), "zone-a")
	for j := range 50 {
		node.Status.Images = append(node.Status.Images,
			corev1.ContainerImage{
				Names: []string{
					fmt.Sprintf("registry.example.com/team/service-%d@"+
						"sha256:%064d", j, j),
					fmt.Sprintf("registry.example.com/team/service-%d:"+
						"2026.12.%d", j, j),
				},
				SizeBytes: int64(100<<20 + j),
			})
	}
	return node
}

// BenchmarkScaleNodeCache reports what an informer cache holds per
// Node, with the images the kubelet lists and without them: the saving
// a transform that drops status.images would make.
func BenchmarkScaleNodeCache(b *testing.B) {
	b.StopTimer()
	const nodes = 2000
	transform := kube.InformerTransform([]byte("scale-test"))
	per := func(drop bool) float64 {
		base := memSample().HeapAlloc
		cache := make([]any, 0, nodes)
		for i := range nodes {
			node := scaleImageNode(i)
			if drop {
				node.Status.Images = nil
			}
			obj, _ := transform(node)
			cache = append(cache, obj)
		}
		held := memSample().HeapAlloc - base
		runtime.KeepAlive(cache)
		return float64(held) / nodes
	}
	with, without := per(false), per(true)
	b.Logf("cached node: %.0f bytes with images, %.0f without", with,
		without)
	b.ReportMetric(with, "bytes/node")
	b.ReportMetric(with-without, "image-bytes/node")
}

// BenchmarkScaleTombstone reports what the model keeps per pod that was
// created and deleted: its record lives for inventory.ChangeRetention.
func BenchmarkScaleTombstone(b *testing.B) {
	b.StopTimer()
	const pods = 20000
	c := newCluster(scaleStart, "")
	w := c.deployment("shop", "api", "registry.example.com/api:1", 1)
	model := inventory.NewModel(inventory.Options{})
	base := memSample().HeapAlloc
	for i := range pods {
		c.entries = c.entries[:0]
		c.now = scaleStart.Add(time.Duration(i) * time.Second)
		pod := w.pod(i, "n1")
		c.create(pod)
		c.remove(pod)
		for _, e := range c.entries {
			_, _ = model.Apply(e.Observation)
		}
	}
	held := memSample().HeapAlloc - base
	stats := model.Stats()
	b.Logf("model after %d created and deleted pods: %+v", pods, stats)
	b.ReportMetric(float64(held)/float64(stats.Tombstones), "bytes/tombstone")
	b.ReportMetric(float64(stats.Tombstones), "tombstones")
	// The application prunes with these two horizons (app/pipeline.go).
	for _, age := range []time.Duration{3 * time.Hour, 25 * time.Hour} {
		now := c.now.Add(age)
		model.PruneKeeping(now.Add(-2*time.Hour),
			now.Add(-inventory.ChangeRetention))
		kept := model.Stats().Tombstones
		b.Logf("tombstones left %v after the last delete: %d", age, kept)
		b.ReportMetric(float64(kept), "tombstones-after-"+age.String())
	}
	runtime.KeepAlive(model)
}

// scaleEvent is a Warning event as the kubelet writes it.
func scaleEvent(i int) *corev1.Event {
	at := metav1.NewTime(scaleStart.Add(time.Duration(i) * time.Second))
	return &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("api-%d-7f9c6b5d4-x%05d.17c1a2b3c4d5", i, i),
			Namespace: fmt.Sprintf("ns-%d", i%50), UID: types.UID(
				fmt.Sprintf("0c8f-%d", i)),
			ResourceVersion:   fmt.Sprint(100000 + i),
			CreationTimestamp: at,
			ManagedFields: []metav1.ManagedFieldsEntry{{
				Manager: "kubelet", Operation: "Update", APIVersion: "v1",
				Time: &at, FieldsV1: &metav1.FieldsV1{Raw: []byte(
					strings.Repeat(`"f:count":{},`, 40))},
			}},
		},
		InvolvedObject: corev1.ObjectReference{
			Kind: "Pod", Namespace: fmt.Sprintf("ns-%d", i%50),
			Name: fmt.Sprintf("api-%d-7f9c6b5d4-x%05d", i, i),
			UID:  types.UID(fmt.Sprintf("1d9e-%d", i)), APIVersion: "v1",
			ResourceVersion: fmt.Sprint(90000 + i),
			FieldPath:       "spec.containers{app}",
		},
		Reason: "Unhealthy", Type: corev1.EventTypeWarning,
		Message: "Readiness probe failed: Get \"http://10.1.2.3:8080/" +
			"healthz\": context deadline exceeded (Client.Timeout " +
			"exceeded while awaiting headers)",
		Source:         corev1.EventSource{Component: "kubelet", Host: "n1"},
		FirstTimestamp: at, LastTimestamp: at, Count: 3,
		ReportingController: "kubelet", ReportingInstance: "n1",
	}
}

// BenchmarkScaleEventCache reports what the Warning event informer
// holds per event after the informer transform, and what it would hold
// if the transform kept only the fields EventNote reads. Events live for
// the API server's TTL, one hour, so a cluster with 50,000 Warnings an
// hour keeps 50,000 of them.
func BenchmarkScaleEventCache(b *testing.B) {
	b.StopTimer()
	const events = 20000
	transform := kube.InformerTransform([]byte("scale-test"))
	per := func(slim bool) float64 {
		base := memSample().HeapAlloc
		cache := make([]any, 0, events)
		for i := range events {
			ev := scaleEvent(i)
			if slim {
				ev = slimEvent(ev)
			}
			obj, _ := transform(ev)
			cache = append(cache, obj)
		}
		held := memSample().HeapAlloc - base
		runtime.KeepAlive(cache)
		return float64(held) / events
	}
	full, slim := per(false), per(true)
	b.Logf("cached event: %.0f bytes as transformed, %.0f slimmed", full,
		slim)
	b.ReportMetric(full, "bytes/event")
	b.ReportMetric(full-slim, "saved-bytes/event")
}

// slimEvent keeps what EventNote reads and nothing else.
func slimEvent(ev *corev1.Event) *corev1.Event {
	return &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{
			Name: ev.Name, Namespace: ev.Namespace, UID: ev.UID},
		InvolvedObject: corev1.ObjectReference{
			Kind: ev.InvolvedObject.Kind, Name: ev.InvolvedObject.Name,
			Namespace: ev.InvolvedObject.Namespace,
			UID:       ev.InvolvedObject.UID, FieldPath: ev.InvolvedObject.
					FieldPath, APIVersion: ev.InvolvedObject.APIVersion},
		Reason: ev.Reason, Type: ev.Type, Message: ev.Message,
		Count: ev.Count, LastTimestamp: ev.LastTimestamp,
		Source: corev1.EventSource{Component: ev.Source.Component},
	}
}

// BenchmarkScaleStateRewrite reports how long the state file takes to
// open and to rewrite when all of it is live data: the copy a start
// makes of an oversized file, and the one the running process makes to
// give free pages back (storage/shrink.go, reclaim.go), during which
// writes wait. The sizes are the 100 MiB of a busy cluster's file and a
// quarter of it.
func BenchmarkScaleStateRewrite(b *testing.B) {
	b.StopTimer()
	for _, c := range []struct{ size, value int }{
		{25 << 20, 300}, {100 << 20, 300}, {100 << 20, 48 << 10},
	} {
		path := filepath.Join(b.TempDir(), "state.db")
		fillState(b, path, c.size, c.value)
		open, rewrite := rewriteTimes(b, path, c.size)
		name := fmt.Sprintf("%dMiB-%dB", c.size>>20, c.value)
		b.Logf("%s: open %s, rewrite %s", name, ms(open), ms(rewrite))
		b.ReportMetric(float64(open)/1e6, "open-ms-"+name)
		b.ReportMetric(float64(rewrite)/1e6, "rewrite-ms-"+name)
	}
}

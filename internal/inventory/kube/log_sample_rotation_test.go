package kube_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// twoReplicas adds a Deployment with two Ready pods, a and b.
func (h *sampleHarness) twoReplicas() inventory.EntityID {
	dep := inventory.CoreID(kube.KindDeployment, "shop", "api")
	set := inventory.CoreID(kube.KindReplicaSet, "shop", "api-5d8f")
	h.put(dep, nil, nil)
	h.put(set, nil, &dep)
	for _, name := range []string{"api-5d8f-a", "api-5d8f-b"} {
		pod := inventory.CoreID(kube.KindPod, "shop", name)
		h.put(pod, map[string]inventory.Value{
			kube.AttrPhase: inventory.Text("Running"),
			kube.AttrReady: inventory.Bool(true)}, &set)
		h.put(inventory.CoreID(kube.KindContainer, "shop", name+"/app"),
			nil, nil)
	}
	return dep
}

// sampled is, per window of workload, B for a burst, e for errors
// without one and . for none, and whether the newest names a failing
// call.
func (h *sampleHarness) sampled(
	workload inventory.EntityID,
) (pattern string, calling bool) {
	for _, o := range h.sent {
		if o.Entity != workload {
			continue
		}
		e, _ := o.Attributes[kube.AttrLogErrors].AsNumber()
		w, _ := o.Attributes[kube.AttrLogWindow].AsNumber()
		b, _ := o.Attributes[kube.AttrLogBaseline].AsNumber()
		s, _ := o.Attributes[kube.AttrLogBaselineSpan].AsNumber()
		switch {
		case kube.IsErrorBurst(e, w, b, s):
			pattern += "B"
		case e > 0:
			pattern += "e"
		default:
			pattern += "."
		}
		_, calling = o.Attributes[kube.AttrLogCallLine]
	}
	return pattern, calling
}

// One of two Ready replicas keeps a stale connection after a database
// failover and logs refused calls in every window; the other is clean.
// The sample reaches the bad replica however long kwatch has run, and
// stays on it: its windows form a failing call, and the burst holds.
func TestLogSampleStaysOnTheReplicaThatFails(t *testing.T) {
	for _, after := range []time.Duration{30 * time.Minute,
		90 * time.Minute, 3 * time.Hour} {
		h := newSampleHarness(t)
		dep := h.twoReplicas()
		began := h.now.Add(after)
		h.reader.answer = func(c inventory.EntityID) []string {
			if c.Name == "api-5d8f-a/app" && !h.now.Before(began) {
				out := []string{"info ok"}
				for range 50 {
					out = append(out, "ERROR db: dial tcp 10.96.4.4:5432: "+
						"connect: connection refused")
				}
				return out
			}
			return []string{"info ok"}
		}
		for range 120 + int(after/(30*time.Second)) {
			h.round.Round(context.Background())
			h.now = h.now.Add(30 * time.Second)
		}
		pattern, calling := h.sampled(dep)
		assert.True(t, calling, "bad from +%v: %s", after, pattern)
		assert.Contains(t, pattern, "BBB", "bad from +%v", after)
		assert.NotRegexp(t, `B.*\.`, pattern,
			"bad from +%v: no clean window once it fails", after)
	}
}

// Without a failure the sample keeps rotating over the replicas, also
// after the first hour.
func TestLogSampleKeepsRotatingAfterTheFirstHour(t *testing.T) {
	h := newSampleHarness(t)
	h.twoReplicas()
	for range 240 {
		h.round.Round(context.Background())
		h.now = h.now.Add(30 * time.Second)
	}
	h.reader.reads = nil
	for range 8 {
		h.round.Round(context.Background())
		h.now = h.now.Add(30 * time.Second)
	}
	names := map[string]bool{}
	for _, c := range h.reader.reads {
		names[c.Name] = true
	}
	assert.Len(t, names, 2, "%v", h.reader.reads)
}

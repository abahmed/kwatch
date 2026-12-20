package pipeline

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
)

// queueStory is a workload that crashes after a quiet start, is told to
// chat, and recovers; the harness has run until its resolve was sent.
type queueStory struct {
	h        *harness
	crashing func() // fails the workload again
}

func tellRecovery(t *testing.T, h *harness) queueStory {
	t.Helper()
	h.add(kube.NodeSchema{}, node("n1", time.Time{}))
	d, rs := deployment("queue")
	d.Status.ReadyReplicas = *d.Spec.Replicas
	h.add(kube.DeploymentSchema(), d)
	h.add(kube.ReplicaSetSchema(), rs)
	healthy := pod("queue-a", rs.Name, "n1", true, h.now)
	h.add(kube.PodSchema{}, healthy)
	h.engine.reconcileDowntime()
	h.run(h.now.Add(5*time.Minute), 10*time.Second)
	translator := kube.NewTranslator(kube.PodSchema{})
	crashing := crashingPod("queue-a", rs.Name, "n1", h.now)
	h.engine.Submit(ctxBackground(),
		translator.Updated(healthy, crashing, h.now)...)
	h.run(h.now.Add(3*time.Minute), 10*time.Second)
	require.NotEmpty(t, h.messages, "the failure is told")
	h.engine.Submit(ctxBackground(), translator.Updated(
		crashing, running(healthy), h.now)...)
	require.True(t, h.runUntil(func() bool {
		return resolvedBy(h, h.messages[0].Key)
	}, h.now.Add(20*time.Minute), 10*time.Second), "the resolve is sent")
	return queueStory{h: h, crashing: func() {
		again := crashingPod("queue-a", rs.Name, "n1", h.now)
		again.ResourceVersion = "again"
		h.engine.Submit(ctxBackground(),
			translator.Updated(running(healthy), again, h.now)...)
	}}
}

// confirmations are the follow-ups the sink received.
func confirmations(h *harness) []notification.Message {
	var out []notification.Message
	for i, d := range h.decisions {
		if d.Reason == incident.ReasonFixConfirmed {
			out = append(out, h.messages[i])
		}
	}
	return out
}

func TestEngineTellsAConfirmedRecoveryOnce(t *testing.T) {
	start := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	story := tellRecovery(t, newHarness(t, start))
	h := story.h
	assert.Empty(t, confirmations(h), "not before the window")

	h.run(h.now.Add(incident.ConfirmWindow+time.Minute), 30*time.Second)
	got := confirmations(h)
	require.Len(t, got, 1)
	assert.True(t, got[0].Confirmation)
	assert.True(t, got[0].SkipPaging)
	assert.True(t, strings.Contains(got[0].Note,
		"Fix confirmed: healthy for 30 minutes."), got[0].Note)
	assert.Equal(t, h.messages[0].Key, got[0].Key)

	h.run(h.now.Add(2*time.Hour), time.Minute)
	assert.Len(t, confirmations(h), 1, "said once")
}

func TestEngineDoesNotConfirmARecoveryThatReturned(t *testing.T) {
	start := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	story := tellRecovery(t, newHarness(t, start))
	h := story.h
	h.run(h.now.Add(10*time.Minute), 30*time.Second)
	story.crashing()
	h.run(h.now.Add(incident.ConfirmWindow+5*time.Minute), 30*time.Second)

	assert.Empty(t, confirmations(h))
}

// An incident only the startup summary named has no thread of its own:
// its resolve is carried by that summary, and nothing follows it.
func TestEngineDoesNotConfirmARecoveryTheSummaryCarried(t *testing.T) {
	start := time.Date(2026, 9, 29, 9, 0, 0, 0, time.UTC)
	h, recover := coldHarness(t, start)
	collect := h.engine.announcer.collect
	require.True(t, h.runUntil(func() bool {
		return collect.Startup.Summary.Complete
	}, start.Add(5*time.Minute), 10*time.Second))
	id := collect.Startup.Summary.Incidents[0]
	recover()
	require.True(t, h.runUntil(func() bool { return resolvedBy(h, id) },
		h.now.Add(10*time.Minute), 10*time.Second))
	h.run(h.now.Add(incident.ConfirmWindow+5*time.Minute), 30*time.Second)

	assert.Empty(t, confirmations(h))
	for _, p := range h.engine.deps.Incidents.Incidents() {
		if p.ID == id {
			assert.False(t, p.Recovery.Told)
		}
	}
}

// A restart after the confirmation does not tell it again; one before it
// still tells it, because the told mark is saved.
func TestEngineConfirmationSurvivesARestart(t *testing.T) {
	start := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	story := tellRecovery(t, newHarness(t, start))
	h := story.h
	beforeConfirm := h.engine.deps.Incidents.Export()
	h.run(h.now.Add(incident.ConfirmWindow+time.Minute), 30*time.Second)
	require.Len(t, confirmations(h), 1)
	afterConfirm := h.engine.deps.Incidents.Export()

	restarted := func(saved []incident.Record) *harness {
		r := newHarnessWith(t, h.now, nil)
		r.engine.deps.Incidents.Restore(saved, time.Time{})
		return r
	}
	again := restarted(afterConfirm)
	again.run(again.now.Add(time.Hour), time.Minute)
	assert.Empty(t, confirmations(again), "not told twice")

	early := restarted(beforeConfirm)
	early.run(early.now.Add(time.Hour), time.Minute)
	assert.Len(t, confirmations(early), 1, "the told mark was saved")
}

// Community says nothing about the fix: who fixed it is Pro detail.
func TestCommunityDoesNotConfirmARecovery(t *testing.T) {
	start := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	h := newHarnessWith(t, start, func(d *Dependencies) {
		d.Entitlements = feature.CommunityEntitlements()
		d.Writer = d.Writer.ForEdition(d.Entitlements, false)
	})
	story := tellRecovery(t, h)
	story.h.run(h.now.Add(incident.ConfirmWindow+5*time.Minute),
		30*time.Second)

	assert.Empty(t, confirmations(h))
}

// A silence or maintenance window that now holds the incident back keeps
// its thread quiet too.
func TestEngineDoesNotConfirmAnIncidentOutOfScope(t *testing.T) {
	start := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	h := newHarness(t, start)
	story := tellRecovery(t, h)
	story.h.engine.announcer.scope = func(incident.Incident) bool {
		return false
	}
	h.run(h.now.Add(incident.ConfirmWindow+5*time.Minute), 30*time.Second)

	assert.Empty(t, confirmations(h))
}

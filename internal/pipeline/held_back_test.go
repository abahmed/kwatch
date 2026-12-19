package pipeline

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/scope"
)

// holdScope holds every finding back for the reason it is set to, and
// lets them in while the reason is empty.
type holdScope struct{ why string }

func (s *holdScope) Allows(inventory.Reader, detection.Finding) bool {
	return s.why == ""
}

func (s *holdScope) Hold(inventory.Reader, detection.Finding) string {
	return s.why
}

// heldRun is a crash loop that is announced, held back for the reason
// held names after startHold, and recovers. It returns the messages.
type heldRun struct {
	h     *harness
	scope *holdScope
}

// newHeldRun announces a crash loop while its scope lets it in.
func newHeldRun(t *testing.T, startHeld string) *heldRun {
	t.Helper()
	start := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	run := &heldRun{scope: &holdScope{why: startHeld}}
	run.h = newHarnessWith(t, start, func(d *Dependencies) {
		d.InScope = IncidentScope(d.Model, run.scope)
		d.HeldBy = IncidentHold(d.Model, run.scope)
	})
	return run
}

// crashAndRecover runs the crash loop for three minutes, changes the
// scope to why, runs two minutes more, then recovers and runs on.
func (r *heldRun) crashAndRecover(t *testing.T, why string) {
	t.Helper()
	h := r.h
	h.add(kube.NodeSchema{}, node("n1", time.Time{}))
	d, rs := deployment("queue")
	d.Status.ReadyReplicas = *d.Spec.Replicas
	h.add(kube.DeploymentSchema(), d)
	h.add(kube.ReplicaSetSchema(), rs)
	healthy := pod("queue-a", rs.Name, "n1", true, h.now)
	h.add(kube.PodSchema{}, healthy)
	tr := kube.NewTranslator(kube.PodSchema{})
	crashing := crashingPod("queue-a", rs.Name, "n1", h.now)
	h.engine.Submit(ctxBackground(), tr.Updated(healthy, crashing, h.now)...)
	h.run(h.now.Add(3*time.Minute), 10*time.Second)
	r.scope.why = why
	h.run(h.now.Add(2*time.Minute), 10*time.Second)
	h.engine.Submit(ctxBackground(),
		tr.Updated(crashing, running(healthy), h.now)...)
	h.run(h.now.Add(10*time.Minute), 10*time.Second)
}

func (r *heldRun) lastNote() string {
	return r.h.messages[len(r.h.messages)-1].Note
}

// An incident people were told about, then silenced, still has its
// recovery posted, and the recovery says it was silenced.
func TestRecoveryOfAToldIncidentThatWasSilencedSaysSo(t *testing.T) {
	run := newHeldRun(t, "")

	run.crashAndRecover(t, scope.HoldSilenced)

	require.Len(t, run.h.messages, 2, "the announcement and the recovery")
	assert.Equal(t, incident.Resolve, run.h.decisions[1].Action)
	assert.Contains(t, run.lastNote(),
		"queue in shop is healthy again (it was silenced at 12:0")
	assert.Contains(t, run.lastNote(), " UTC).")
}

// Maintenance says so in the same place.
func TestRecoveryOfAToldIncidentUnderMaintenanceSaysSo(t *testing.T) {
	run := newHeldRun(t, "")

	run.crashAndRecover(t, scope.HoldMaintenance)

	require.Len(t, run.h.messages, 2)
	assert.Contains(t, run.lastNote(), "(it was under maintenance at 12:0")
}

// An incident nobody was told about stays quiet through its recovery.
func TestRecoveryOfAnUntoldSilencedIncidentStaysQuiet(t *testing.T) {
	run := newHeldRun(t, scope.HoldSilenced)

	run.crashAndRecover(t, scope.HoldSilenced)

	assert.Empty(t, run.h.messages)
}

// A silence that was lifted again before the recovery leaves the
// recovery as it was: nothing held the incident back at the end.
func TestRecoveryAfterTheSilenceWasLiftedIsUnlabelled(t *testing.T) {
	run := newHeldRun(t, "")

	run.crashAndRecover(t, "")

	require.Len(t, run.h.messages, 2)
	assert.NotContains(t, run.lastNote(), "(it was")
}

// The pagers hear the recovery of a held back page like any other: it
// closes the alert they opened.
func TestHeldBackResolveStillClosesThePage(t *testing.T) {
	e, sent := scopeHarness(t)
	announce := incident.Decision{Action: incident.Announce,
		Incident: incident.Incident{ID: "a", Tier: incident.Page}}
	e.announcer.send(ctxBackground(), announce, scopeNow)
	e.announcer.setHeld("a", heldState{why: incident.HeldSilenced,
		since: scopeNow})

	e.announcer.send(ctxBackground(), resolveOf("a", ""), scopeNow)

	require.Len(t, *sent, 2)
	closing := (*sent)[1]
	assert.False(t, closing.SkipPaging, "the alert is closed")
	assert.True(t, strings.Contains(closing.Note, "(it was silenced at "),
		closing.Note)
	assert.Empty(t, e.announcer.holds, "forgotten once told")
}

// An acknowledgement on the incident is said the same way.
func TestResolveOfAnAcknowledgedIncidentSaysSo(t *testing.T) {
	e, sent := scopeHarness(t)
	d := resolveOf("a", "")
	d.Incident.Ack = &incident.Ack{Note: "looking into it"}

	e.announcer.send(ctxBackground(), d, scopeNow)

	require.Len(t, *sent, 1)
	assert.Contains(t, (*sent)[0].Note,
		`(it was acknowledged: "looking into it")`)
}

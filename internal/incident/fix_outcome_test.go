package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

const (
	oldError = "panic: missing key DB_PASSWORD_V2"
	newError = "panic: cannot parse tax table version 9"
)

// containerCrash is a crash loop of a container that left said.
func containerCrash(
	id inventory.EntityID, since time.Duration, said string,
) detection.Finding {
	f := sig(id, reasons.CrashLoopBackOff, detection.Critical)
	f.Mode, f.Since = detection.ModeCrashLoop, at(since)
	if said != "" {
		f.Evidence = []detection.Evidence{
			{Label: detection.EvidenceError, Value: said}}
	}
	return f
}

// attemptOn announces a crash loop that left oldError and rolls the
// workload out again three minutes in; the new crash leaves said.
func attemptOn(t *testing.T, said string) *rig {
	t.Helper()
	r := newRig(t, Config{})
	deploy, _ := r.workloadRig(t, 1, 0, 40)
	container := entity(kube.KindContainer, "api-1.app")
	r.raise(at(0), containerCrash(container, 0, oldError))
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")
	r.change(deploy, 3*time.Minute, rollout("15"))
	r.touch(at(3*time.Minute), deploy)
	wantNone(t, r.tick(at(3*time.Minute)))
	r.raise(at(4*time.Minute),
		containerCrash(container, 4*time.Minute, said))
	return r
}

// toldUntil are the decisions of r's ticks from from until to.
func toldUntil(r *rig, from, to time.Duration) []Decision {
	var told []Decision
	for now := from; now <= to; now += 30 * time.Second {
		told = append(told, r.tick(at(now))...)
	}
	return told
}

func TestNewErrorAfterAFixAttemptIsToldOnce(t *testing.T) {
	r := attemptOn(t, newError)
	told := toldUntil(r, 4*time.Minute, time.Hour)
	wantAction(t, told, Update, ReasonFixStillFailing)
	fails := told[0].Incident.Pending.NewFailure()
	require.NotNil(t, fails)
	assert.Equal(t, newError, fails.Evidence[0].Value)
	p := r.only()
	assert.Nil(t, p.Pending.NewFailure(), "only on that update")
}

func TestSameErrorAfterAFixAttemptSaysNothing(t *testing.T) {
	r := attemptOn(t, oldError)
	wantNone(t, toldUntil(r, 4*time.Minute, time.Hour))
}

// The marks are saved with the attempt, so a restart inside FixWatch
// still tells a new error from the old one, and one long after it says
// nothing.
func TestRestartInsideTheWatchStillKnowsTheOldError(t *testing.T) {
	for _, c := range []struct {
		name    string
		said    string
		restart time.Duration
		want    int
	}{
		{"new error", newError, 8 * time.Minute, 1},
		{"same error", oldError, 8 * time.Minute, 0},
		{"long after", newError, 3 * time.Hour, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := attemptOn(t, c.said)
			wantNone(t, r.tick(at(5*time.Minute)))
			fresh := newRig(t, Config{})
			fresh.workloadRig(t, 1, 0, 40)
			fresh.m.Restore(r.m.Export(), at(c.restart+10*time.Minute))
			fresh.raise(at(c.restart), containerCrash(
				entity(kube.KindContainer, "api-1.app"),
				4*time.Minute, c.said))
			told := toldUntil(fresh, c.restart, c.restart+time.Hour)
			var late int
			for _, d := range told {
				if d.Reason == ReasonFixStillFailing {
					late++
				}
			}
			assert.Equal(t, c.want, late)
		})
	}
}

func TestNewFailureNeedsSomethingToCompare(t *testing.T) {
	id := entity(kube.KindContainer, "api-1.app")
	attempt := rollout("15")
	attempt.Entity, attempt.At =
		entity(kube.KindDeployment, "api"), at(3*time.Minute)
	pull := containerCrash(id, 4*time.Minute, "")
	pull.Mode = detection.ModeImagePull
	for _, c := range []struct {
		name   string
		before []detection.Finding
		now    detection.Finding
		want   bool
	}{
		{"nothing noted", nil,
			containerCrash(id, 4*time.Minute, newError), false},
		{"other mode", []detection.Finding{containerCrash(id, 0, "")},
			pull, true},
		{"same mode", []detection.Finding{containerCrash(id, 0, "")},
			containerCrash(id, 4*time.Minute, ""), false},
		{"old pod", []detection.Finding{containerCrash(id, 0, oldError)},
			containerCrash(id, time.Minute, newError), false},
		{"error known only now",
			[]detection.Finding{containerCrash(id, 0, "")},
			containerCrash(id, 4*time.Minute, newError), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := &Incident{Attempt: &attempt}
			for _, f := range c.before {
				p.Members = map[detection.Key]detection.Finding{f.Key(): f}
				p.noteFailures(attempt)
			}
			p.Members = map[detection.Key]detection.Finding{
				c.now.Key(): c.now}
			assert.Equal(t, c.want, p.newFailure() != nil)
		})
	}
}

// Just after a failed attempt its rollout misses its deadline and the
// cause moves to it: the same story. A failure of another workload is
// news at any time.
func TestFailedAttemptSettlesQuietlyButNotForOthers(t *testing.T) {
	r := attemptOn(t, oldError)
	deploy := entity(kube.KindDeployment, "api")
	wantNone(t, toldUntil(r, 4*time.Minute, 14*time.Minute))
	p := r.only()
	require.True(t, p.AttemptFailed())
	r.m.mu.Lock()
	r.m.incidents[p.ID].Cause = &rootcause.CauseRecord{Root: deploy,
		Rule: "rollout", Change: p.Attempt}
	r.m.mu.Unlock()
	wantNone(t, toldUntil(r, 14*time.Minute, time.Hour))

	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	live := r.m.incidents[p.ID]
	assert.True(t, r.m.attemptSettling(live, at(15*time.Minute)))
	assert.False(t, r.m.attemptSettling(live, at(24*time.Minute)))
	other := crashSig(entity(kube.KindPod, "db-1"))
	live.Members[other.Key()] = other
	assert.False(t, r.m.attemptSettling(live, at(15*time.Minute)))
}

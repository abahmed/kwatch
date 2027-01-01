package incident

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A member a restored incident was saved with comes back without a note:
// people heard of it before the restart. One that recovered in this run
// and fails again is news, as in a run without a restart.
func TestRestoredMemberBackAfterItRecoveredIsNoted(t *testing.T) {
	pod := inventory.CoreID("pod", "service-a", "a")
	f := detection.Finding{Entity: pod, Reason: "CrashLoopBackOff",
		Summary: "Pod keeps crashing"}
	p := &Incident{restored: true, formerKeys: []detection.Key{f.Key()}}
	require.True(t, rejoined(p, f), "a saved member is not noted again")

	p.noteRecovered(at(time.Minute), f)

	require.NotEmpty(t, p.Timeline)
	last := p.Timeline[len(p.Timeline)-1]
	assert.True(t, strings.HasPrefix(last.Text, RecoveredPrefix), last.Text)
	assert.False(t, rejoined(p, f), "back after its recovery, it is news")
}

// The run before saw a change to the root of a restored incident before
// it saved its clocks, and kept the incident as it was: after a restart
// that change is no news, and the failures saved with the incident go
// back to it. A change made after that save is news.
func TestRestoredIncidentIgnoresAChangeSeenBeforeTheSave(t *testing.T) {
	for _, tc := range []struct {
		name    string
		saved   time.Duration
		rejoins bool
	}{
		{"seen before the save", 9 * time.Minute, true},
		{"made after the save", 7 * time.Minute, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCascade()
			records := savedCascade(t, c)
			r := newRig(t, Config{})
			c.model(r)
			r.change(c.db, 8*time.Minute, image("db:1", "db:2"))
			r.m.Restore(records, at(20*time.Minute))
			r.m.RestoredStarts(at(tc.saved))
			r.raise(at(10*time.Minute), c.dbDown, c.apiDown)

			held := r.of(c.db).Members
			assert.Equal(t, tc.rejoins, hasKey(held, c.apiDown.Key()))
		})
	}
}

// A restored incident whose root never failed by itself, a Secret the
// pods of app cannot read, keeps app's failure although the rebuilt
// model no longer ties it to the Secret: the evidence may be gone. A
// check that rules the Secret out is evidence the model holds, so the
// failure moves as it would in a run without a restart. A candidate
// dropped for another reason rules nothing out.
func TestRestoredIncidentLetsGoOfAFailureWhoseRootIsRuledOut(t *testing.T) {
	for _, tc := range []struct {
		name  string
		veto  bool
		keeps bool
	}{
		{"ruled out", true, false},
		{"below the floor", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secret := entity(kube.KindSecret, "creds")
			old := newRig(t, Config{})
			_, _, appPod := dbAndApp(old)
			old.observe(secret)
			old.cause(appPod, secret, "creds lacks a key")
			down := crashSig(appPod)
			old.raise(at(0), down)
			tickEvery(old, 0, 5*time.Minute)
			require.Equal(t, secret, old.only().Root)

			r := newRig(t, Config{})
			dbAndApp(r)
			r.observe(secret)
			r.m.Restore(old.m.Export(), at(20*time.Minute))
			r.raise(at(6*time.Minute), down)
			require.Equal(t, secret, r.ofMember(down).Root)

			r.rule.rejected[appPod] = []explain.Rejection{{
				Root: secret, Reason: "its change was undone",
				Vetoed: tc.veto}}
			r.raise(at(7*time.Minute), down)

			kept := r.ofMember(down).Root == secret
			assert.Equal(t, tc.keeps, kept)
		})
	}
}

func hasKey(
	members map[detection.Key]detection.Finding, key detection.Key,
) bool {
	_, ok := members[key]
	return ok
}

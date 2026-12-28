package incident

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The recurrence line calls the error the same only when both sides are
// known and equal.
func TestRecurrenceSaysTheSameErrorOnlyWhenItIs(t *testing.T) {
	past := toldAgo(2, detection.ModeCrashLoop)
	past.Errors = []string{"error:a"}
	for said, want := range map[string]string{
		"error:a": "Seen once in the last 30 days, on " +
			past.Opened.UTC().Format("2 Jan") + ", with the same error.",
		"error:b": "Seen once in the last 30 days.",
		"":        "Seen once in the last 30 days.",
	} {
		p := recIncident(past)
		if said != "" {
			p.marks.Errors = []string{said}
		}
		assert.Equal(t, want, p.RecurrenceAt(recNow).Sentence(recNow))
	}
}

func TestNoteErrorsKeepsEachErrorOnce(t *testing.T) {
	id := entity(kube.KindContainer, "api-1.app")
	p := &Incident{Members: map[detection.Key]detection.Finding{}}
	for _, said := range []string{oldError, oldError, newError, ""} {
		f := containerCrash(id, 0, said)
		p.Members[f.Key()] = f
		p.noteErrors()
	}
	assert.Len(t, p.marks.Errors, 2)
	assert.NotContains(t, p.marks.Errors[0], "panic", "only a hash is kept")
}

// Only a change that puts back every value the last one replaced, made
// after it and before the failure, undid it.
func TestLastFixUndoneNeedsTheOldValuesBack(t *testing.T) {
	fix := imageAt(-120, "v3", "v4")
	early := imageAt(-180, "v2", "v3")
	for _, c := range []struct {
		name   string
		change inventory.Change
		want   bool
	}{
		{"put back", imageAt(-5, "v4", "v3"), true},
		{"another version", imageAt(-5, "v4", "v5"), false},
		{"before the fix", early, false},
		{"after it failed again", imageAt(10, "v4", "v3"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			past := Incident{FixedBy: &fix}
			o := Occurrence{Heard: true, Resolved: at(-time.Hour),
				Ended: endedBy(&past)}
			require.NotNil(t, o.Ended)
			p := Incident{Opened: at(0), History: []Occurrence{o}}
			p.Journal.Changes = []inventory.Change{c.change}
			assert.Equal(t, c.want, p.LastFixUndone() != nil)
		})
	}
	unknown := imageAt(0, "", "v4")
	assert.Nil(t, endedBy(&Incident{FixedBy: &unknown}))
	assert.Nil(t, endedBy(&Incident{}))
}

// A workload counts as recovered when all its replicas are ready, not
// when its findings merely went away.
func TestPartsNameWhatRecoveredAndWhatStillFails(t *testing.T) {
	r := newRig(t, Config{})
	deploys := map[string]inventory.EntityID{}
	p := &Incident{Belongs: Belongs{},
		Members: map[detection.Key]detection.Finding{}}
	fail := func(name string) detection.Finding {
		f := crashSig(entity(kube.KindPod, name+"-1"))
		p.Members[f.Key()] = f
		p.Belongs[f.Entity] = deploys[name]
		return f
	}
	ready := func(name string, n float64) {
		deploys[name] = entity(kube.KindDeployment, name)
		r.setAttrs(deploys[name], map[string]inventory.Value{
			kube.AttrReplicas:      inventory.Number(2),
			kube.AttrReadyReplicas: inventory.Number(n)})
	}
	ready("api", 2)
	ready("cart", 1)
	ready("orders", 0)
	api, cart := fail("api"), fail("cart")
	fail("orders")
	r.m.Apply(r.snapshot(at(0)), nil, nil)
	p.noteReached()
	assert.Nil(t, r.m.partsOf(p), "nothing recovered yet")

	delete(p.Members, api.Key())
	delete(p.Members, cart.Key())
	got := r.m.partsOf(p)
	require.NotNil(t, got)
	assert.Equal(t, []inventory.EntityID{deploys["api"]}, got.Recovered,
		"cart is not fully ready")
	assert.Equal(t, []inventory.EntityID{deploys["orders"]}, got.Failing)

	clear(p.Members)
	assert.Nil(t, r.m.partsOf(p), "the resolve says it all")
}

// Only the newest change of the fields counts: bob undid alice's fix, but
// carol put it back before the failure returned.
func TestFixPutBackAgainIsNotUndone(t *testing.T) {
	fix := imageAt(-120, "v3", "v4")
	o := Occurrence{Heard: true, Resolved: at(-time.Hour),
		Ended: endedBy(&Incident{FixedBy: &fix})}
	bob, carol := imageAt(-30, "v4", "v3"), imageAt(-10, "v3", "v4")
	p := Incident{Opened: at(0), History: []Occurrence{o}}
	p.Journal.Changes = []inventory.Change{bob, carol}
	assert.Nil(t, p.LastFixUndone(), "the fix is in place")

	p.Journal.Changes = []inventory.Change{bob}
	assert.NotNil(t, p.LastFixUndone())

	other := imageAt(-10, "a", "b")
	other.Fields[0].Path = "spec.template.env.MODE"
	p.Journal.Changes = []inventory.Change{bob, other}
	assert.NotNil(t, p.LastFixUndone(), "another field was edited since")

	for len(other.Fields) < maxChangeFields {
		other.Fields = append(other.Fields, other.Fields[0])
	}
	p.Journal.Changes = []inventory.Change{bob, other}
	assert.Nil(t, p.LastFixUndone(), "its other fields may be cut")
}

// More errors than are kept must not rotate the marks: they are saved with
// the record, which would then change on every look.
func TestNoteErrorsStopsAtTheLimit(t *testing.T) {
	p := &Incident{Members: map[detection.Key]detection.Finding{}}
	for i := range maxErrorMarks + 3 {
		f := containerCrash(entity(kube.KindContainer,
			fmt.Sprintf("api-%d.app", i)), 0,
			"panic: unknown plugin "+strings.Repeat("x", i+1))
		p.Members[f.Key()] = f
	}
	p.noteErrors()
	first := slices.Clone(p.marks.Errors)
	require.Len(t, first, maxErrorMarks)
	for range 3 {
		p.noteErrors()
		assert.Equal(t, first, p.marks.Errors)
	}
}

// A text is normalised once, however often the incident is looked at.
func TestNoteErrorsReadsATextOnce(t *testing.T) {
	f := containerCrash(entity(kube.KindContainer, "api-1.app"), 0, oldError)
	p := &Incident{Members: map[detection.Key]detection.Finding{f.Key(): f}}
	require.Len(t, p.unreadErrors(), 1)
	p.noteErrors()
	assert.Empty(t, p.unreadErrors())
	p.forgetFailures()
	assert.Len(t, p.unreadErrors(), 1, "a new occurrence reads its own")
}

// The words, the name and the undo of the last recovery describe one
// change, even when the root changed too.
func TestLastFixNamesWhoMadeTheChangeItWords(t *testing.T) {
	alice := imageAt(-120, "v3", "v4")
	alice.Actor = "alice"
	carol := inventory.Change{Entity: entity(kube.KindSecret, "db-creds"),
		At: alice.At.Add(time.Minute), Created: true, Actor: "carol"}
	ended := func(changes ...inventory.Change) Occurrence {
		p := &Incident{Fix: FixChange, FixedBy: &alice,
			Opened: alice.At.Add(-time.Minute)}
		p.Journal.Changes = changes
		p.Recovery.After = recoveredAfter(nil, p, carol.At.Add(time.Minute))
		return occurrenceOf(p)
	}
	o := ended(carol)
	assert.Equal(t, "creation of Secret db-creds", o.FixWhat)
	assert.Equal(t, "carol", o.FixBy)
	assert.Nil(t, o.Ended, "an undo of alice's rollout is not one of it")

	carol.Actor = ""
	assert.Empty(t, ended(carol).FixBy, "nobody is named by guess")

	alice.Commit = "952c55b"
	same := ended()
	assert.Equal(t, "deploy of commit 952c55b to api", same.FixWhat)
	assert.Equal(t, "alice", same.FixBy)
	assert.NotNil(t, same.Ended, "both are the same change")
}

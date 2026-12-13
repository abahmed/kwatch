package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// graceFixture is a Deployment whose two pods crash, saved with a
// title about the first pod; the restore grace ends at graceEndsAt.
type graceFixture struct {
	deploy     inventory.EntityID
	podA, podB detection.Finding
	r          *rig
}

const graceEndsAt = 10 * time.Minute

func newGraceFixture(t *testing.T) graceFixture {
	t.Helper()
	r := newRig(t, Config{})
	deploy := entity(kube.KindDeployment, "api")
	f := graceFixture{deploy: deploy, r: r,
		podA: podOf(r, deploy, "api-1"), podB: podOf(r, deploy, "api-2")}
	rec := Record{ID: "inc-old", Root: deploy, State: Open,
		Tier: Digest, Opened: at(-time.Hour), Announced: at(-time.Hour),
		Problem:      "Pod api-1 in shop keeps crashing",
		Members:      []inventory.EntityID{f.podA.Entity, f.podB.Entity},
		MemberKeys:   []detection.Key{f.podA.Key(), f.podB.Key()},
		TitledFor:    []detection.Key{f.podA.Key(), f.podB.Key()},
		TitleSubject: f.podA.Entity}
	r.m.Restore([]Record{rec}, at(graceEndsAt))
	return f
}

// A restored incident gets its members back one by one: the title's
// subject coming back an Apply after the others did not leave, so the
// title stays, also after the grace.
func TestSubjectBackLateAfterRestartKeepsTitle(t *testing.T) {
	f := newGraceFixture(t)
	f.r.raise(at(0), f.podB)
	require.Equal(t, "inc-old", f.r.idOf(f.deploy))
	assert.Empty(t, untitledIDs(f.r.m), "the subject is still awaited")

	f.r.raise(at(time.Second), f.podB, f.podA)
	f.r.tick(at(graceEndsAt + time.Minute))
	assert.Empty(t, untitledIDs(f.r.m), "the subject came back")
}

// A subject that never comes back left the story: when the grace ends
// the title is written again, once.
func TestSubjectNotBackAfterGraceRetitlesOnce(t *testing.T) {
	f := newGraceFixture(t)
	f.r.raise(at(0), f.podB)
	assert.Empty(t, untitledIDs(f.r.m), "inside the grace")

	f.r.tick(at(graceEndsAt + time.Minute))
	assert.Equal(t, []string{"inc-old"}, untitledIDs(f.r.m))
	f.r.m.SetProblemAbout("inc-old", "api-2 keeps crashing", "",
		f.podB.Entity)
	f.r.tick(at(graceEndsAt + 2*time.Minute))
	f.r.raise(at(graceEndsAt+3*time.Minute), f.podB)
	assert.Empty(t, untitledIDs(f.r.m), "titled once")
}

// legacyRig restores f's record saved before titles kept a subject:
// its timeline knows the first pod, which the title names.
func legacyRig(t *testing.T, f graceFixture) *rig {
	t.Helper()
	rec := f.r.m.Export()[0]
	rec.TitleSubject = inventory.EntityID{}
	podA := f.podA.Entity
	rec.Timeline = []Event{{At: at(-time.Hour), Text: "joined",
		Entity: &podA}}
	r := newRig(t, Config{})
	podOf(r, f.deploy, "api-1")
	podOf(r, f.deploy, "api-2")
	r.m.Restore([]Record{rec}, at(graceEndsAt))
	r.raise(at(0), f.podB)
	assert.Empty(t, untitledIDs(r.m), "the named pod is awaited")
	return r
}

// A title saved without its subject names a pod that comes back an
// Apply late: the title stays.
func TestLegacyTitleNamingAPodBackLateStays(t *testing.T) {
	f := newGraceFixture(t)
	r := legacyRig(t, f)
	r.raise(at(time.Second), f.podB, f.podA)
	r.tick(at(graceEndsAt + time.Minute))
	assert.Empty(t, untitledIDs(r.m), "the named pod came back")
}

// The one check of a legacy title's words is not used up inside the
// grace: a named pod that never comes back re-titles it after, once.
func TestLegacyTitleNamingAPodNotBackRetitlesAfterGrace(t *testing.T) {
	f := newGraceFixture(t)
	r := legacyRig(t, f)
	r.tick(at(graceEndsAt + time.Minute))
	assert.Equal(t, []string{"inc-old"}, untitledIDs(r.m))
	r.m.SetProblemAbout("inc-old", "api-2 keeps crashing", "",
		f.podB.Entity)
	r.raise(at(graceEndsAt+2*time.Minute), f.podB)
	assert.Empty(t, untitledIDs(r.m), "titled once")
}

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

// subjectFixture is a Service with no endpoints, the two hooks calling
// it and a Secret that once failed in the same incident.
type subjectFixture struct {
	svc          inventory.EntityID
	hookA, hookB detection.Finding
	secret       inventory.EntityID
}

func newSubjectFixture() subjectFixture {
	svc := inventory.CoreID(kube.KindService, "shop", "hook-svc")
	hookA := sig(inventory.CoreID(kube.KindMutatingWebhook, "", "hook-a"),
		reasons.WebhookNoEndpoints, detection.Info)
	hookA.Leftover = svc
	hookB := hookA
	hookB.Entity = inventory.CoreID(kube.KindValidatingHook, "", "hook-b")
	return subjectFixture{svc: svc, hookA: hookA, hookB: hookB,
		secret: inventory.CoreID(kube.KindSecret, "shop", "service-a-tls")}
}

// record is the saved incident of f: its members are the two hooks
// under the Service as cause, and its title was written about the
// object about.
func (f subjectFixture) record(about inventory.EntityID) Record {
	return Record{ID: "inc-old", Root: f.svc, State: Open,
		Tier: Digest, Opened: at(-time.Hour), Announced: at(-time.Hour),
		Cause: &rootcause.CauseRecord{Root: f.svc, Rule: "test"},
		Problem: "Secret service-a-tls in shop has an expired " +
			"certificate because service hook-svc has no endpoints",
		Members:      []inventory.EntityID{f.hookA.Entity, f.hookB.Entity},
		MemberKeys:   []detection.Key{f.hookA.Key(), f.hookB.Key()},
		TitledFor:    []detection.Key{f.hookA.Key(), f.hookB.Key()},
		TitleSubject: about}
}

// restoredRig restores rec and raises the two hooks again.
func (f subjectFixture) restoredRig(t *testing.T, rec Record) *rig {
	t.Helper()
	r := newRig(t, Config{})
	r.m.Restore([]Record{rec}, at(10*time.Minute))
	r.raise(at(0), f.hookA, f.hookB)
	require.Equal(t, "inc-old", r.idOf(f.svc))
	return r
}

// retitledOnce asserts the incident is due a title now, and once: the
// title written then is about a member, so nothing is due after it.
func retitledOnce(t *testing.T, r *rig, f subjectFixture) {
	t.Helper()
	require.Equal(t, []string{"inc-old"}, untitledIDs(r.m))
	r.m.SetProblemAbout("inc-old", "hook-a has no endpoints", "",
		f.hookA.Entity)
	r.raise(at(time.Minute), f.hookA, f.hookB)
	r.clear(at(2*time.Minute), f.hookB)
	assert.Empty(t, untitledIDs(r.m), "titled once")
}

// A title written about an object that is no longer a failing member
// of its incident is written again, once.
func TestTitleAboutAnObjectThatLeftIsWrittenAgain(t *testing.T) {
	f := newSubjectFixture()
	r := f.restoredRig(t, f.record(f.secret))
	retitledOnce(t, r, f)
}

// A record saved before the title's subject was kept: its title names
// an object the incident's timeline knew and that is no longer in it,
// so it is written again, once.
func TestLegacyTitleNamingAnObjectThatLeftIsWrittenAgain(t *testing.T) {
	f := newSubjectFixture()
	rec := f.record(inventory.EntityID{})
	secret := f.secret
	rec.Timeline = []Event{{At: at(-time.Hour), Text: "joined",
		Entity: &secret}, {At: at(-30 * time.Minute), Text: "recovered",
		Entity: &secret}}
	r := f.restoredRig(t, rec)
	retitledOnce(t, r, f)
}

// A title about a member still failing, or about the cause, stays.
func TestTitleAboutAnObjectStillInItStays(t *testing.T) {
	f := newSubjectFixture()
	for _, about := range []inventory.EntityID{f.hookA.Entity, f.svc} {
		r := f.restoredRig(t, f.record(about))
		assert.Empty(t, untitledIDs(r.m), about.String())
	}
	rec := f.record(inventory.EntityID{})
	rec.Problem = "hook-a and hook-b call hook-svc, which has no endpoints"
	hook := f.hookA.Entity
	rec.Timeline = []Event{{At: at(-time.Hour), Text: "joined",
		Entity: &hook}}
	r := f.restoredRig(t, rec)
	assert.Empty(t, untitledIDs(r.m), "legacy title naming members")
}

// A member other than the title's subject that recovers keeps the
// title; the subject recovering while others still fail does not.
func TestSubjectRecoveryRetitlesOtherRecoveriesDoNot(t *testing.T) {
	f := newSubjectFixture()
	r := f.restoredRig(t, f.record(f.hookA.Entity))
	r.clear(at(time.Minute), f.hookB)
	assert.Empty(t, untitledIDs(r.m), "another member recovered")

	r.raise(at(2*time.Minute), f.hookB)
	assert.Empty(t, untitledIDs(r.m), "the member failing again")
	r.clear(at(3*time.Minute), f.hookA)
	assert.Equal(t, []string{"inc-old"}, untitledIDs(r.m),
		"the subject recovered")
}

// A subject saved with the title survives a restart.
func TestTitleSubjectIsSaved(t *testing.T) {
	f := newSubjectFixture()
	r := f.restoredRig(t, f.record(f.hookA.Entity))
	saved, ok := r.m.ExportOf("inc-old")
	require.True(t, ok)
	assert.Equal(t, f.hookA.Entity, saved.TitleSubject)
}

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
)

// titledFixture is a webhook whose backend Service is gone, the two
// webhook configurations calling it, an expired certificate of another
// install in the same namespace and that install's stuck release.
type titledFixture struct {
	hookSvc, release         inventory.EntityID
	hook, other, cert, stuck detection.Finding
}

func newTitledFixture() titledFixture {
	hookSvc := inventory.CoreID(kube.KindService, "apps", "otel-webhook")
	hook := sig(inventory.CoreID(kube.KindMutatingWebhook, "", "otel"),
		reasons.WebhookNoEndpoints, detection.Info)
	hook.Leftover = hookSvc
	other := hook
	other.Entity = inventory.CoreID(kube.KindValidatingHook, "", "otel")
	release := kube.HelmReleaseID("apps", "engine")
	return titledFixture{hookSvc: hookSvc, release: release,
		hook: hook, other: other,
		cert: sig(inventory.CoreID(kube.KindSecret, "apps",
			"engine-svc.apps.svc.engine-tls-pair"),
			reasons.TLSCertExpired, detection.Warning),
		stuck: sig(release, reasons.HelmReleaseStuck, detection.Info)}
}

func untitledIDs(m *Manager) []string {
	var out []string
	for _, p := range m.TakeUntitled() {
		out = append(out, p.ID)
	}
	return out
}

// A title written for a member that recovered stays; when that member
// fails again and another incident takes it, the title is written
// again, though nothing else about the incident changed.
func TestTitleIsWrittenAgainWhenItsMemberFailsElsewhere(t *testing.T) {
	f := newTitledFixture()
	grouped := f.cert
	grouped.Leftover = f.hookSvc
	r := newRig(t, Config{})
	r.raise(at(0), f.hook, f.other, grouped)
	id := r.idOf(f.hookSvc)
	require.Contains(t, r.of(f.hookSvc).Members, f.cert.Key())
	require.Contains(t, untitledIDs(r.m), id)
	r.m.SetProblem(id, "Secret engine-tls-pair expired", "")
	saved, _ := r.m.ExportOf(id)
	assert.Contains(t, saved.TitledFor, f.cert.Key(), "saved with it")

	r.clear(at(time.Minute), grouped)
	assert.NotContains(t, untitledIDs(r.m), id, "a recovery keeps it")

	r.raise(at(2*time.Minute), f.cert, f.stuck)

	require.Contains(t, r.of(f.release).Members, f.cert.Key())
	assert.Contains(t, untitledIDs(r.m), id)
}

// A restored incident whose title was written for a member that had
// left before the record was saved: this session places that member in
// another incident, so the title is written again.
func TestRestoredTitleOfAMemberThatLeftEarlierIsWrittenAgain(
	t *testing.T,
) {
	f := newTitledFixture()
	record := Record{ID: "inc-old", Root: f.hookSvc, State: Open,
		Tier: Digest, Opened: at(-time.Hour), Announced: at(-time.Hour),
		Problem:    "Secret engine-tls-pair has an expired certificate",
		Members:    []inventory.EntityID{f.hook.Entity, f.other.Entity},
		MemberKeys: []detection.Key{f.hook.Key(), f.other.Key()},
		TitledFor: []detection.Key{f.cert.Key(), f.hook.Key(),
			f.other.Key()}}
	r := newRig(t, Config{})
	r.m.Restore([]Record{record}, at(10*time.Minute))

	r.raise(at(0), f.hook, f.other, f.cert, f.stuck)

	require.Equal(t, "inc-old", r.idOf(f.hookSvc))
	require.Contains(t, r.of(f.release).Members, f.cert.Key())
	assert.Contains(t, untitledIDs(r.m), "inc-old")
}

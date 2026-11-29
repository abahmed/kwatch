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

// A restored incident was titled in an earlier session for a member
// that this session places elsewhere: the certificate of a removed
// engine now groups with the engine's release. The incident says the
// member went, and its title is written again from what it holds now.
func TestRestoredIncidentIsRetitledWhenAMemberMovedAway(t *testing.T) {
	hookSvc := inventory.CoreID(kube.KindService, "apps", "otel-webhook")
	hook := sig(inventory.CoreID(kube.KindMutatingWebhook, "", "otel"),
		reasons.WebhookNoEndpoints, detection.Info)
	hook.Leftover = hookSvc
	other := hook
	other.Entity = inventory.CoreID(kube.KindValidatingHook, "", "otel")
	cert := sig(inventory.CoreID(kube.KindSecret, "apps",
		"engine-svc.apps.svc.engine-tls-pair"), reasons.TLSCertExpired,
		detection.Warning)
	release := kube.HelmReleaseID("apps", "engine")
	record := Record{ID: "inc-old", Root: hookSvc, State: Open,
		Tier: Digest, Opened: at(-time.Hour), Announced: at(-time.Hour),
		Problem: "Secret engine-svc.apps.svc.engine-tls-pair has an " +
			"expired certificate because service otel-webhook has no " +
			"ready endpoints",
		Members: []inventory.EntityID{hook.Entity, other.Entity,
			cert.Entity},
		MemberKeys: []detection.Key{hook.Key(), other.Key(), cert.Key()}}
	r := newRig(t, Config{})
	r.m.Restore([]Record{record}, at(10*time.Minute))

	r.raise(at(0), hook, other, cert,
		sig(release, reasons.HelmReleaseStuck, detection.Info))

	require.Equal(t, release, r.of(release).Root)
	assert.Contains(t, r.of(release).Members, cert.Key())
	var due []string
	for _, p := range r.m.TakeUntitled() {
		due = append(due, p.ID)
	}
	assert.Contains(t, due, "inc-old", "titled again")
	p := r.of(hookSvc)
	require.Equal(t, "inc-old", p.ID)
	assert.NotContains(t, p.Members, cert.Key())
	last := p.Timeline[len(p.Timeline)-1]
	assert.Contains(t, last.Text, "engine-tls-pair is now explained by "+
		"helmrelease apps/engine")
}

// A restored member that comes back to its own incident changes
// nothing: the title of the earlier session stays.
func TestRestoredMemberBackHomeKeepsTheTitle(t *testing.T) {
	hook := sig(inventory.CoreID(kube.KindMutatingWebhook, "", "otel"),
		reasons.WebhookNoEndpoints, detection.Info)
	record := Record{ID: "inc-old", Root: hook.Entity, State: Open,
		Tier: Digest, Opened: at(-time.Hour), Announced: at(-time.Hour),
		Problem:    "Mutating webhook otel has no ready endpoints",
		Members:    []inventory.EntityID{hook.Entity},
		MemberKeys: []detection.Key{hook.Key()}}
	r := newRig(t, Config{})
	r.m.Restore([]Record{record}, at(10*time.Minute))

	r.raise(at(0), hook)

	assert.Empty(t, r.m.TakeUntitled())
	assert.Equal(t, "inc-old", r.of(hook.Entity).ID)
}

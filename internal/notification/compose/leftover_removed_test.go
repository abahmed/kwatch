package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A group rooted at a Deployment that does not exist says it does not
// exist, never that it has no ready pods, even when its webhooks find
// the Service it ran behind without pods.
func TestRemovedDeploymentGroupSaysItDoesNotExist(t *testing.T) {
	p := groupAt(inventory.CoreID("deployment", "mesh", "meshd"),
		leftoverFinding("mutatingwebhookconfiguration", "", "injector",
			reasons.WebhookNoEndpoints),
		leftoverFinding("poddisruptionbudget", "mesh", "meshd",
			reasons.PdbSelectsNothing))
	p.RootMissing = true

	got := NewWriter("", nil).ProblemTitle(p, nil, revisionNow)

	assert.Equal(t, "Leftovers of a removed controller (2 objects): "+
		"deployment meshd in mesh does not exist.", got)
}

// A group rooted at a Helm release stuck uninstalling is titled by the
// release, even with webhooks among its members: they do not call it.
func TestReleaseGroupWithWebhooksIsTitledByTheRelease(t *testing.T) {
	p := groupAt(inventory.CoreID("helmrelease", "apps", "engine"),
		leftoverFinding("validatingwebhookconfiguration", "", "a",
			reasons.WebhookBackendNotFound),
		leftoverFinding("secret", "apps", "engine-tls",
			reasons.TLSCertExpired))

	got := NewWriter("", nil).ProblemTitle(p, nil, revisionNow)

	assert.Contains(t, got, "Leftovers of removed controller")
	assert.NotContains(t, got, "webhooks call")
}

// A leftover of another install never leads an incident whose cause
// is a Service its own webhooks call, and is never joined to that
// cause with "because": the certificate is not why the Service has no
// pods.
func TestForeignLeftoverNeverLeadsTheCause(t *testing.T) {
	root := inventory.CoreID("service", "apps", "telemetry-webhook")
	hook := leftoverFinding("mutatingwebhookconfiguration", "",
		"telemetry-mutation", reasons.WebhookNoEndpoints)
	hook.Leftover = root
	foreign := leftoverFinding("secret", "apps",
		"engine-svc.apps.svc.engine-tls-pair", reasons.TLSCertExpired)
	foreign.Leftover = inventory.CoreID("helmrelease", "apps", "engine")

	assert.Equal(t, hook.Entity,
		leadFailure(root, []detection.Finding{foreign, hook}).Entity)

	p := groupAt(root)
	p.Members[foreign.Key()] = foreign
	p.Cause = &rootcause.CauseRecord{Root: root, Score: 0.9,
		Rule: "service-no-endpoints"}
	got := NewWriter("", nil).ProblemTitle(p, nil, revisionNow)
	assert.NotContains(t, got, "because")
}

// The member that made a group of leftovers louder than the digest is
// named after the lead, in its own words.
func TestLoudLeftoverIsNamed(t *testing.T) {
	loud := leftoverFinding("validatingwebhookconfiguration", "",
		"validator", reasons.WebhookNoEndpoints)
	loud.Severity = detection.Warning
	loud.Summary = "Admission webhook backend meshd has no ready pods"
	p := groupAt(inventory.CoreID("deployment", "mesh", "meshd"), loud,
		leftoverFinding("poddisruptionbudget", "mesh", "meshd",
			reasons.PdbSelectsNothing))
	f := caseFacts{p: p, members: sortedMembers(p)}

	got := leftoverLoudSentences(f)

	if assert.Len(t, got, 1) {
		assert.Contains(t, got[0].text, "validator")
		assert.Contains(t, got[0].text, "admission webhook backend meshd")
	}
}

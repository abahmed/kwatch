package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// missingIssuerFacts is a workload whose pods reference a Secret a
// Certificate never made, because the issuer the Certificate names
// does not exist.
func missingIssuerFacts() (caseFacts, inventory.EntityID) {
	app := inventory.CoreID(kube.KindDeployment, "shop", "api-service")
	issuer := inventory.EntityID{Group: "cert-manager.io",
		Kind: "clusterissuer", Name: "corp-ca"}
	cert := inventory.EntityID{Group: "cert-manager.io",
		Kind: "certificate", Namespace: "shop", Name: "api-tls"}
	pod := inventory.CoreID(kube.KindPod, "shop", "api-service-7f-a")
	var f caseFacts
	f.p.Root, f.p.Impact = issuer, []inventory.EntityID{app}
	f.p.Cause = &rootcause.CauseRecord{Rule: "tool-dependency-missing",
		Root: issuer, Chain: []inventory.EntityID{issuer, cert},
		Score: .95}
	f.lead, f.ok = detection.Finding{Entity: pod,
		Reason:   "ProjectedSecretMissing",
		Severity: detection.Critical,
		Summary:  "Pod references api-tls, which does not exist"}, true
	return f, app
}

// The missing object the pods reference is the Certificate the cause
// explains: the lead says the workload's state, the cause the rest.
func TestSymptomNamingALinkOfTheCauseIsNotTheLead(t *testing.T) {
	f, app := missingIssuerFacts()
	text, own := symptomOf(f, app)
	assert.False(t, own)
	assert.NotContains(t, text, "api-tls")
	assert.Contains(t, text, "is failing")
}

// A state that names nothing on the cause's chain is still the lead.
func TestSymptomNamingNoLinkOfTheCauseStays(t *testing.T) {
	f, app := missingIssuerFacts()
	f.lead.Summary = "Pod references db-creds, which does not exist"
	text, own := symptomOf(f, app)
	assert.True(t, own)
	assert.Contains(t, text, "db-creds")
}

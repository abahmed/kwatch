package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func missingServiceFacts(
	rule, line string, proofs ...rootcause.Proof,
) caseFacts {
	service := inventory.CoreID(kube.KindService, "shop", "servce-b")
	api := inventory.CoreID(kube.KindDeployment, "shop", "api")
	crash := inventory.CoreID(kube.KindContainer, "shop", "api-1-a/app")
	member := detection.Finding{Entity: crash, Reason: "CrashLoopBackOff",
		Severity: detection.Critical}
	if line != "" {
		member.Evidence = []detection.Evidence{{
			Label: detection.EvidenceError, Value: line}}
	}
	return caseFacts{
		p: incident.Incident{Root: service,
			Impact: []inventory.EntityID{api},
			Cause: &rootcause.CauseRecord{Rule: rule, Root: service,
				Proof: proofs}},
		members: []detection.Finding{member},
	}
}

func TestMissingServiceSaysWhatIsCalledQuotesAndSuggests(t *testing.T) {
	line := "dial tcp: lookup servce-b.shop.svc.cluster.local: no such host"
	got := missingServiceSentences(missingServiceFacts(
		"missing-service-called", line, rootcause.Proof{
			Code: rootcause.ProofMissingCall, Count: 8080,
			Fields: []string{"service-b"}}))

	want := "api calls servce-b:8080 and fails with \"" + line + "\", " +
		"but there is no Service servce-b in shop. A Service named " +
		"service-b exists."
	if len(got) != 1 || plainQuotes(got[0].text) != want {
		t.Fatalf("got %+v\nwant %q", got, want)
	}
}

func TestMissingServiceFromConfigurationQuotesNothing(t *testing.T) {
	got := missingServiceSentences(missingServiceFacts(
		"missing-service-configured", "panic: configuration invalid"))

	if len(got) != 1 || strings.Contains(got[0].text, "fails with") ||
		strings.Contains(got[0].text, "exists") ||
		!strings.Contains(got[0].text, "api calls servce-b, but there is no") {
		t.Fatalf("got %+v", got)
	}
}

func TestMissingServiceIgnoresOtherCauses(t *testing.T) {
	if got := missingServiceSentences(missingServiceFacts("self",
		"")); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

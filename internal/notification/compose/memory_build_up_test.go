package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A leak in an edited script is told as memory that builds up; a kill
// right after the start is not.
func TestMemoryThatBuildsUpAfterAConfigEdit(t *testing.T) {
	cases := []struct {
		label, value string
		want         bool
	}{
		{detection.EvidenceRanFor, "2m22s", true},
		{detection.EvidenceKilledAfter, "1m50s", true},
		{detection.EvidenceKilledAfter, "10s", false},
	}
	for _, c := range cases {
		f := caseFacts{
			p: incident.Incident{Cause: &rootcause.CauseRecord{
				Root: inventory.EntityID{Kind: kube.KindConfigMap,
					Namespace: "shop", Name: "api-code"}}},
			members: []detection.Finding{{Reason: reasons.OOMKilled,
				Severity: detection.Warning,
				Evidence: []detection.Evidence{
					{Label: detection.EvidenceMemoryLimit, Value: "192Mi"},
					{Label: c.label, Value: c.value}}}},
		}
		got := buildUpSentences(f)
		if len(got) > 0 != c.want {
			t.Errorf("%s %s: got %v", c.label, c.value, got)
			continue
		}
		if c.want && !strings.Contains(got[0].text, "OOMKilled") {
			t.Errorf("the kill is not named: %s", got[0].text)
		}
	}
}

// The sentence stays when another one already tells the memory readings.
func TestMemoryBuildUpSurvivesACarriedMemoryFact(t *testing.T) {
	f := caseFacts{
		p: incident.Incident{Cause: &rootcause.CauseRecord{
			Root: inventory.EntityID{Kind: kube.KindConfigMap,
				Namespace: "shop", Name: "api-code"}}},
		members: []detection.Finding{{Reason: reasons.OOMKilled,
			Severity: detection.Warning, Evidence: []detection.Evidence{
				{Label: detection.EvidenceRanFor, Value: "4m10s"}}}},
	}
	out := arrange(append([]sentence{{part: partProof, text: "It jumped.",
		weight: weightWhyNow, carries: []factKey{factMemory}}},
		buildUpSentences(f)...))
	if len(out) != 2 {
		t.Errorf("got %d sentences, want both: %v", len(out), out)
	}
}

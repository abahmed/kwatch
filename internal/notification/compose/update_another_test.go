package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// claimWithoutClass is a claim that failed because its storage class
// does not exist, in an incident that had told of the claim before.
func claimWithoutClass(claim, before string) incident.Decision {
	class := inventory.CoreID(kube.KindStorageClass, "", "ssd")
	id := inventory.CoreID(kube.KindPVC, "shop", claim)
	finding := detection.Finding{Entity: id,
		Reason: reasons.ProvisioningFailed, Health: detection.Failing,
		Severity: detection.Warning, Since: writerNow}
	return incident.Decision{Action: incident.Update,
		Reason: incident.ReasonFailingAgain,
		Incident: incident.Incident{ID: "inc-1", Root: class,
			Tier: incident.Notify, State: incident.Open, RepeatCount: 2,
			Subject: inventory.CoreID(
				kube.KindPVC, "shop", before),
			Members: map[detection.Key]detection.Finding{
				finding.Key(): finding},
			Impact: []inventory.EntityID{id},
			Cause: &rootcause.CauseRecord{Root: class, Mode: "Missing",
				Rule: explain.RuleStorageClassMissing, Score: 0.95,
				Chain: []inventory.EntityID{class, id}},
		}}
}

func TestWriteFailingAgainWithAnotherObjectTellsItsOwnFailure(
	t *testing.T,
) {
	msg := Writer{}.Write(claimWithoutClass("data-new", "data-old"),
		writerNow.Add(time.Minute))

	assert.NotContains(t, msg.Note, "failing again")
	assert.Contains(t, msg.Note, "data-new")
	assert.Contains(t, msg.Note, "storage class ssd does not exist")
}

func TestWriteFailingAgainWithTheSameObjectKeepsTheCount(t *testing.T) {
	msg := Writer{}.Write(claimWithoutClass("data", "data"),
		writerNow.Add(time.Minute))

	assert.Contains(t, msg.Note, "is failing again: 2nd time")
}

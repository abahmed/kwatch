package compose

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// rivalIncident is a claim whose own state and the scheduler explain its
// failure alike.
func rivalIncident() incident.Incident {
	claim := inventory.CoreID("resourceclaim", "ml", "gpu-claim")
	sched := inventory.CoreID("scheduling", "", "cannot allocate all claims")
	unallocated := detection.Finding{Entity: claim,
		Reason: "ResourceClaimUnallocated", Severity: detection.Warning,
		Since: at(0, 0), Summary: "ResourceClaim is failing"}
	return incident.Incident{ID: "inc-1", Root: claim, Tier: incident.Notify,
		State: incident.Open, Opened: at(0, 0), Revision: 2,
		Members: members(unallocated),
		Cause: &rootcause.CauseRecord{Rule: "resource-claim-unallocated",
			Root: claim, Score: 0.69, RootFindings: []detection.Finding{
				unallocated},
			Rival: &rootcause.CauseRecord{Rule: "scheduler-capacity",
				Root: sched, Score: 0.85}}}
}

// A rival that only says the subject is failing is the subject's own
// state again: the possible cause is told as what the subject lacks,
// among the possibilities kwatch could not confirm.
func TestRivalPossibilityDoesNotRestateTheSubjectAsACause(t *testing.T) {
	p := rivalIncident()

	msg := Writer{}.Write(announce(p), at(6, 0))

	assert.Equal(t, 1, strings.Count(msg.Title, "gpu-claim"), msg.Title)
	assert.Contains(t, msg.Title, "kwatch could not confirm a cause")
	assert.Contains(t, msg.Note, "Possibilities kwatch could not "+
		"confirm: it has no device allocated, so its pod cannot start "+
		"or the scheduler rejects every node")
}

// A revision that ends between two causes that fit alike learned no cause:
// the update must not say that one is known now.
func TestRevisionToAnUnconfirmedCauseDoesNotClaimOne(t *testing.T) {
	p := rivalIncident()
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonCauseRevised}

	msg := Writer{}.Write(d, revisionNow)

	assert.Contains(t, msg.Title, "could not confirm a cause")
	assert.NotContains(t, msg.Title, "Cause now known")
}

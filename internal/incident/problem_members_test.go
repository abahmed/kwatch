package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A failing member that joins with a reason the title already names is
// another object failing: the title is written again for the new set.
func TestJoinedMemberRetitles(t *testing.T) {
	m, p := titled(t)
	id := inventory.CoreID(kube.KindContainer, "shop", "api-2/app")
	f := detection.Finding{Entity: id, Reason: "LivenessProbeFailed",
		Mode: detection.ModeProbeLiveness, Health: detection.Failing}
	p.Members[f.Key()] = f

	m.noteProblem(p, at(0))

	assert.Len(t, m.TakeUntitled(), 1)
}

// A member now held by another incident left this one's story, whatever
// path moved it: the title is written again without it.
func TestMemberInAnotherIncidentRetitles(t *testing.T) {
	m, p := titled(t)
	k, _ := titleMember("FailedPreStopHook", "FailedPreStopHook")
	delete(p.Members, k)
	m.byMember = map[detection.Key]string{k: "b"}

	m.noteProblem(p, at(0))

	assert.Len(t, m.TakeUntitled(), 1)
}

// Another root or another merged outage is another subject.
func TestRegroupedRootRetitles(t *testing.T) {
	m, p := titled(t)
	p.Merged = append(p.Merged, inventory.CoreID(kube.KindNode, "", "n2"))

	m.noteProblem(p, at(0))

	require.Len(t, m.TakeUntitled(), 1)
	m.noteProblem(p, at(0))
	assert.Empty(t, m.TakeUntitled(), "titled once per change")
}

// A related incident is named by its problem title, not by the lead of
// its last message, which may be an update.
func TestRelatedIsNamedByTheProblemTitle(t *testing.T) {
	q := &Incident{ID: "q", Problem: "api is…",
		ProblemFull: "api is crashing", Headline: "Update: api is worse"}

	assert.Equal(t, "api is crashing", relatedOf(q).Title)
	q.Problem, q.ProblemFull = "", ""
	assert.Equal(t, "Update: api is worse", relatedOf(q).Title,
		"a record without a problem title")
}

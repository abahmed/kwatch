package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A finding whose numbers alone moved replaces the stored copy, so a
// later message quotes the latest restart count, and keeps the
// young-node fact the incident layer added when it joined; it asks for
// no message.
func TestRestatedMemberTakesTheNewNumbersAndKeepsItsMarks(t *testing.T) {
	m := NewManager(Config{}, nil)
	pod := entity(kube.KindPod, "a")
	key := detection.Key{Entity: pod, Reason: "CrashLoopBackOff"}
	young := detection.Evidence{Label: detection.EvidenceYoungNode,
		Value: "node-a 3"}
	p := &Incident{ID: "i", Root: pod,
		Members: map[detection.Key]detection.Finding{key: {Entity: pod,
			Reason: key.Reason, Evidence: []detection.Evidence{
				{Label: "restarts", Value: "3"}, young}}}}
	m.incidents["i"], m.byMember[key] = p, "i"

	m.Restate([]detection.Finding{{Entity: pod, Reason: key.Reason,
		Evidence: []detection.Evidence{{Label: "restarts", Value: "41"}}}})

	assert.Equal(t, []detection.Evidence{
		{Label: "restarts", Value: "41"}, young}, p.Members[key].Evidence)
	assert.Empty(t, m.changed, "a growing count is not news")
}

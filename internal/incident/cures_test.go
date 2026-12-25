package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestCuresKnownKeepsRecentCuresInOrder(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	api := inventory.CoreID(kube.KindDeployment, "shop", "api")
	flags := inventory.CoreID(kube.KindConfigMap, "shop", "flags")
	keys := inventory.CoreID(kube.KindSecret, "shop", "keys")
	cure := func(on inventory.EntityID) *Cure {
		return &Cure{On: on, Workloads: []inventory.EntityID{api}}
	}
	modes := []detection.Mode{detection.ModeCrashLoop}
	p := &Incident{State: Resolved, Resolved: now.Add(-time.Hour),
		Recovery: Recovery{Cure: cure(keys)},
		History: []Occurrence{
			{Resolved: now.Add(-2 * time.Hour), Modes: modes,
				Cure: cure(flags)},
			{Resolved: now.Add(-RecurrenceWindow - time.Hour),
				Modes: modes, Cure: cure(flags)},
			{Resolved: now.Add(-3 * time.Hour), Modes: modes},
		}}
	m := &Manager{incidents: map[string]*Incident{"a": p}}

	got := m.curesKnown(now)[api]
	if assert.Len(t, got, 2, "the old one and the unknown one are left out") {
		assert.Equal(t, flags, got[0].On)
		assert.Equal(t, modes, got[0].Modes)
		assert.Equal(t, keys, got[1].On)
	}
	p.State = Open
	assert.Len(t, m.curesKnown(now)[api], 1, "it has not ended yet")
}

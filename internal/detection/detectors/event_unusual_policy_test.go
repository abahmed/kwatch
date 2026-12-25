package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// A policy engine reports what it denied on the policy itself.
func TestPolicyViolationsAreNotThePolicysFailure(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	for group, want := range map[string]int{
		"policies.kyverno.io": 0, "example.com": 1} {
		model := inventory.NewModel(inventory.Options{})
		id := inventory.NewEntityID(group, "validatingpolicy", "", "team")
		model.Apply(inventory.Observation{Kind: inventory.Observed,
			Entity: id, At: now, Source: "test"})
		model.Apply(inventory.Observation{Kind: inventory.Noted,
			Entity: id, At: now, Source: "events", Note: inventory.Note{
				Source: "events", Reason: "PolicyViolation", Warning: true,
				Message: "Deployment shop/web: [team] fail", Count: 5,
				At: now, FirstSeen: now.Add(-time.Minute)}})
		e, _ := model.Entity(id)
		assert.Len(t, unusualEvents(detection.Context{Model: model,
			Now: now}, e), want, group)
	}
}

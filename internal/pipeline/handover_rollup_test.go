package pipeline

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A restored incident that only a roll-up told, handed over to another
// one after the restart, has no thread of its own to say "Moved" in:
// like the same move without a restart, it closes for the alert
// providers alone.
func TestHandoverOfRolledUpIncidentHasNoChatThread(t *testing.T) {
	e, sent := scopeHarness(t)
	handover := resolveOf("a", "b")
	handover.Handover = true
	handover.Incident.Delivery.MarkRolledUp(1)

	e.announcer.send(context.Background(), handover, scopeNow)

	assert.Empty(t, *sent, "no chat message: it closes for the record")
}

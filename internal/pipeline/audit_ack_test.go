package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// An acknowledgement update says something new although the incident's
// fingerprint did not change, so it is not an unchanged update.
func TestAckUpdatesHaveContentOfTheirOwn(t *testing.T) {
	p := incident.Incident{Digest: "abc"}
	acked := contentHash(incident.Decision{Incident: p,
		Reason: incident.ReasonAcknowledged})
	removed := contentHash(incident.Decision{Incident: p,
		Reason: incident.ReasonAckRemoved})
	material := contentHash(incident.Decision{Incident: p,
		Reason: incident.ReasonMaterialChange})

	assert.NotEqual(t, material, acked)
	assert.NotEqual(t, material, removed)
	assert.NotEqual(t, acked, removed)
}

// The same root told first as a possibility and then as the known cause is
// not the same message twice.
func TestAConfirmedCauseIsNewContent(t *testing.T) {
	d := incident.Decision{Incident: incident.Incident{Digest: "abc"}}
	hash := func(confidence string) string {
		return AuditEntry(d, notification.Message{Confidence: confidence},
			time.Time{}).ContentHash
	}

	assert.NotEqual(t, hash(""), hash("high"))
	assert.Equal(t, hash("likely"), hash("high"))
}

package scorecard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/audit"
)

// A note sent at the digest tier reaches people, so it is a
// notification, but it interrupts no one: it adds nothing to the
// messages of its incident.
func TestScoreQuietThreadNotesAreNotIncidentMessages(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	entries := []audit.Entry{{Timestamp: now, Incident: "a",
		Action: audit.ActionCreate, Tier: "notify"}}
	for i := range 4 {
		entries = append(entries, audit.Entry{
			Timestamp: now.Add(time.Duration(i+1) * time.Hour),
			Incident:  "a", Action: audit.ActionUpdate, Tier: "digest"})
	}

	report := Score(entries)

	assert.Equal(t, 5, report.Notifications)
	assert.Equal(t, 4, report.Updates)
	assert.Equal(t, 1, report.MaxPerIncident)
}

// A digest-tier incident's first message is still one of its messages.
func TestScoreCountsDigestTierAnnouncement(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	report := Score([]audit.Entry{{Timestamp: now, Incident: "a",
		Action: audit.ActionCreate, Tier: "digest"}})
	assert.Equal(t, 1, report.MaxPerIncident)
}

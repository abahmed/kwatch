package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// confirmedIncident is a recovered incident that resolved and held for
// the confirm window, fixed as fix says.
func confirmedIncident(
	fix incident.Fix, by *inventory.Change,
) incident.Incident {
	p := podCrash(incident.Notify)
	p.State = incident.Resolved
	p.Resolved = time.Date(2024, 1, 15, 10, 42, 0, 0, time.UTC)
	p.Fix, p.FixedBy = fix, by
	p.Recovery = incident.Recovery{Watching: true, Told: true,
		ConfirmedAt: p.Resolved.Add(incident.ConfirmWindow)}
	return p
}

func rollbackTo13() *inventory.Change {
	return &inventory.Change{Revision: "13", Actor: "alice"}
}

func TestWriteFixConfirmedSaysHowLongItHeldAndWhatFixedIt(t *testing.T) {
	tests := []struct {
		name string
		p    incident.Incident
		want string
	}{
		{"a rollback is credited",
			confirmedIncident(incident.FixRollback, rollbackTo13()),
			"✅ Fix confirmed: healthy for 30 minutes. " +
				"Rollback to revision 13 held."},
		{"a config fix is credited",
			confirmedIncident(incident.FixConfig, &inventory.Change{}),
			"✅ Fix confirmed: healthy for 30 minutes. " +
				"Config fix held."},
		{"a bare change names nothing",
			confirmedIncident(incident.FixChange, &inventory.Change{}),
			"✅ Fix confirmed: healthy for 30 minutes."},
		{"no change seen",
			confirmedIncident(incident.FixNone, nil),
			"✅ Fix confirmed: healthy for 30 minutes."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, ok := Writer{}.WriteFixConfirmed(tt.p, writerNow)
			require.True(t, ok)
			assert.Equal(t, tt.want, msg.Note)
			assert.Equal(t, tt.want, msg.Short)
			assert.NotContains(t, msg.Note, "will")
		})
	}
}

// The confirmation is a follow-up for a thread: not a resolve, not an
// opening, not a page, and never for the pagers.
func TestFixConfirmedIsAQuietFollowUp(t *testing.T) {
	p := confirmedIncident(incident.FixRollback, rollbackTo13())
	p.Tier = incident.Page
	msg, ok := Writer{}.WriteFixConfirmed(p, writerNow)
	require.True(t, ok)

	assert.True(t, msg.Confirmation)
	assert.True(t, msg.SkipPaging)
	assert.False(t, msg.Resolved())
	assert.False(t, msg.IsOpening())
	assert.False(t, msg.IsPage())
	assert.Equal(t, p.ID, msg.Key)
}

// Who fixed it is a fix fact, which Community does not tell: it says
// nothing, like "did not hold". Nor is an unconfirmed recovery told.
func TestFixConfirmedFollowsTheEditionAndTheConfirmation(t *testing.T) {
	p := confirmedIncident(incident.FixRollback, rollbackTo13())
	_, ok := Writer{Community: true}.WriteFixConfirmed(p, writerNow)
	assert.False(t, ok, "community")

	p.Recovery.ConfirmedAt = time.Time{}
	_, ok = Writer{}.WriteFixConfirmed(p, writerNow)
	assert.False(t, ok, "not confirmed")
}

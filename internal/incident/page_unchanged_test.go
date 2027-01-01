package incident

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// loweredPage runs a page with no news to the update that lowers it, at
// its weekly reminder, and returns the time of that update.
func loweredPage(t *testing.T) (*rig, time.Time) {
	t.Helper()
	r, start := pagedRig(t)
	first := start.Add(PageRemindAfter)
	wantAction(t, r.tick(first), Update, ReasonReminder)
	lowered := first.Add(RemindEvery)
	ds := r.tick(lowered)
	wantAction(t, ds, Update, ReasonTierLowered)
	require.Equal(t, Notify, ds[0].Incident.Tier)
	require.True(t, ds[0].Incident.EasedUnchanged())
	return r, lowered
}

// A page that failed the same way for a week is lowered to a
// notification once, with one update that says why, and is reminded of
// weekly from then on: no more page, and no more messages than before.
func TestUnchangedPageIsLoweredOnceAndRemindedWeekly(t *testing.T) {
	r, lowered := loweredPage(t)

	assert.Contains(t, AlertLevelText(r.only().Journal.Level), "7 days")
	messages := 0
	for now := lowered; now.Before(lowered.Add(3 * RemindEvery)); now =
		now.Add(time.Hour) {
		for _, d := range r.tick(now.Add(time.Hour)) {
			messages++
			assert.Equal(t, ReasonReminder, d.Reason)
			assert.Equal(t, Notify, d.Incident.Tier)
		}
	}
	assert.Equal(t, 3, messages, "one reminder a week")
}

// A page whose failure grew during the week is news: it is not lowered
// at the reminder due before the news, only a week after the news. The
// update told it in full, so that reminder waits a week after it too
// (reminderDue), and it is the lowering.
func TestPageWithNewsIsNotLowered(t *testing.T) {
	r, start := pagedRig(t)
	first := start.Add(PageRemindAfter)
	wantAction(t, r.tick(first), Update, ReasonReminder)
	news := start.Add(3 * 24 * time.Hour)
	r.raise(news, sig(inventory.CoreID(kube.KindNode, "", "n1"),
		"NodeMemoryPressure", detection.Critical))
	update := news.Add(MaterialGap)
	wantAction(t, r.tick(update), Update, ReasonMaterialChange)

	wantNone(t, r.tick(first.Add(RemindEvery)))
	assert.Equal(t, Page, r.only().Tier)
	ds := r.tick(update.Add(RemindEvery))
	wantAction(t, ds, Update, ReasonTierLowered)
}

// A page lowered for being unchanged pages again when it gets worse.
func TestLoweredPagePagesAgainWhenItWorsens(t *testing.T) {
	r, lowered := loweredPage(t)
	worse := lowered.Add(time.Hour)
	r.raise(worse, sig(inventory.CoreID(kube.KindNode, "", "n1"),
		"NodeMemoryPressure", detection.Critical))

	ds := r.tick(worse.Add(MaterialGap))
	wantAction(t, ds, Update, ReasonMaterialChange)
	assert.Equal(t, Page, ds[0].Incident.Tier)
	assert.False(t, ds[0].Incident.EasedUnchanged())
}

// The lowering is saved with the incident: after a restart it is still
// a notification, not a page raised again.
func TestLoweredPageStaysLoweredAfterARestart(t *testing.T) {
	old, lowered := loweredPage(t)
	raw, err := json.Marshal(old.m.Export())
	require.NoError(t, err)
	var recs []Record
	require.NoError(t, json.Unmarshal(raw, &recs))
	require.Len(t, recs, 1)
	require.NotEmpty(t, recs[0].PageEased)

	fresh := newRig(t, Config{})
	fresh.model = old.model
	back := lowered.Add(time.Hour)
	fresh.m.Restore(recs, back)
	fresh.raise(back, nodeDown())
	for now := back; now.Before(back.Add(time.Hour)); now =
		now.Add(time.Minute) {
		for _, d := range fresh.tick(now) {
			assert.NotEqual(t, Page, d.Incident.Tier, d.Reason)
		}
	}
	assert.Equal(t, Notify, fresh.only().Tier)
}

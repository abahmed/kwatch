package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
)

// The update that lowers an eased page goes to the providers that keep
// alerts by key only: chat is not told, and it is not carried by any
// chat message, so a cluster without a pager logs it as paging only.
func TestTierLoweredUpdateIsPagingOnly(t *testing.T) {
	e, seen := holdsHarness(t, incident.Notify, "n")
	d := decisionOf(e, "n", incident.Update)
	d.Reason = incident.ReasonTierLowered
	e.announcer.send(context.Background(), d, holdsNow)
	require.Len(t, *seen, 1)
	m := (*seen)[0]
	require.True(t, m.PagingOnly, "for the pagers only")
	require.Empty(t, m.ChatCarrier, "no chat message carries it")
	require.Contains(t, m.ShortText(), "no longer urgent")
}

// A page lowered for failing unchanged for a week tells its thread
// too, in plain words, as well as the pagers.
func TestUnchangedPageLoweringReachesChat(t *testing.T) {
	var seen []notification.Message
	sink := func(_ context.Context, _ incident.Decision,
		m notification.Message,
	) {
		if m.Carrier == "" {
			seen = append(seen, m)
		}
	}
	e := newTestEngine(t, &fakeClock{now: holdsNow}, sink, nil)
	e.deps.Incidents.Restore([]incident.Record{{
		ID: "n", Tier: incident.Notify, State: incident.Open,
		Root: inventory.EntityID{Kind: kube.KindDeployment,
			Namespace: "shop", Name: "service-a"},
		Opened: holdsNow.Add(-time.Minute), Announced: holdsNow,
		PagedKnown: true, Marks: incident.Marks{PageEased: "k"},
	}}, time.Time{})
	d := decisionOf(e, "n", incident.Update)
	d.Reason = incident.ReasonTierLowered
	e.announcer.send(context.Background(), d, holdsNow)
	require.Len(t, seen, 1)
	require.False(t, seen[0].PagingOnly, "the thread is told too")
	require.Contains(t, seen[0].ShortText(),
		"has been failing unchanged for 7 days: moved from urgent to "+
			"needs attention. A new or worse failure pages again.")
}

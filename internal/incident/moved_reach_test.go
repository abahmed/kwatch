package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// takeoverRig has a chat-told incident "old" whose failures went to "new",
// an announced incident at tier, opened long before so the move is not
// a quiet one. It ticks once and returns the "Moved" resolve of old.
func takeoverRig(t *testing.T, tier Tier, demoted bool) Decision {
	t.Helper()
	m := NewManager(Config{}, nil)
	key := detection.Key{Entity: entity(kube.KindPod, "a"), Reason: "R"}
	// A member worth its tier, so the tick neither lowers nor raises it.
	severity := detection.Info
	if tier >= Notify {
		severity = detection.Warning
	}
	target := &Incident{ID: "new", State: Open, Tier: tier,
		Opened: at(0), Announced: at(0),
		Members: map[detection.Key]detection.Finding{
			key: {Severity: severity}}}
	if demoted {
		target.Delivery.MarkDemoted()
	}
	m.incidents["new"] = target
	m.incidents["old"] = &Incident{ID: "old", SupersededBy: "new",
		State: Open, Tier: Notify, Opened: at(0), Announced: at(0),
		decided: map[detection.Key]struct{}{key: {}}}

	ds, _ := m.Tick(at(time.Hour))
	for _, d := range ds {
		if d.Incident.ID == "old" {
			require.Equal(t, Resolve, d.Action)
			require.Equal(t, ReasonSuperseded, d.Reason)
			return d
		}
	}
	require.FailNow(t, "no Moved resolve", "%+v", ds)
	return Decision{}
}

// A thread told in the chat learns where its failures went when the
// incident that took them over is never posted: the daily summary, or
// nowhere. One the chat shows (its tier, or a thread it kept after it
// fell to the digest) needs no such pointer.
func TestMovedSaysWhereAnUnpostedTakeoverIs(t *testing.T) {
	cases := []struct {
		name    string
		tier    Tier
		demoted bool
		want    MovedReach
	}{
		{"digest", Digest, false, ReachSummary},
		{"silent", Silent, false, ReachNone},
		{"notify", Notify, false, ReachChat},
		{"page", Page, false, ReachChat},
		{"digest with a thread", Digest, true, ReachChat},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := takeoverRig(t, tc.tier, tc.demoted)
			assert.Equal(t, "new", d.Incident.Moved.Into)
			assert.Equal(t, tc.want, d.Incident.Moved.IntoReach)
		})
	}
}

// A digest-tier incident closes in the digest, not in a chat thread: it
// gets no pointer of its own.
func TestMovedDigestLineGetsNoPointer(t *testing.T) {
	p := &Incident{Tier: Digest, SupersededBy: "new"}
	m := NewManager(Config{}, nil)
	m.incidents["new"] = &Incident{ID: "new", Tier: Digest}

	m.recordMove(p)

	assert.Equal(t, ReachChat, p.Moved.IntoReach)
}

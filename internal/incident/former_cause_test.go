package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// An incident that lost its cause when it moved to the failing workload
// goes back to the root it left when the failure brings the cause again:
// a missing claim is named again when it goes missing again.
func TestFailureBackToFormerRootBringsItsCause(t *testing.T) {
	r := newRig(t, Config{})
	_, _, crash := storyRig(t, r)
	r.raise(at(0), crash)
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")
	p := r.m.incidents[r.only().ID]
	claim := entity(kube.KindPVC, "data")
	move := func() {
		p.formerRoot, p.rerootedAt = claim, at(time.Minute)
		r.m.former[claim.String()] = p.ID
	}
	now, deploy := at(2*time.Minute), p.Root
	cause := &rootcause.CauseRecord{Root: claim,
		Rule: "claim-not-usable", Score: .9}
	node := &rootcause.CauseRecord{Root: entity(kube.KindNode, "n1"),
		Rule: "node", Score: .9}

	move()
	p.Cause = node
	got := r.m.retakeFormer(now, crash,
		placement{root: claim, cause: cause})
	assert.Equal(t, deploy, got.root)
	assert.Nil(t, got.cause, "a cause already stated stays")

	move()
	p.Cause = nil
	got = r.m.retakeFormer(now, crash,
		placement{root: claim, cause: cause})
	require.Equal(t, claim, got.root)
	assert.Same(t, cause, got.cause)
	assert.Equal(t, claim, p.Root, "one thread, back at its cause")
}

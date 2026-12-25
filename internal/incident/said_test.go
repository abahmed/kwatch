package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func TestARevisionBackToWhatWasSaidRepeatsIt(t *testing.T) {
	api := inventory.CoreID(kube.KindService, "shop", "api")
	db := inventory.CoreID(kube.KindService, "shop", "db")
	p := &Incident{Root: api, Tier: Notify, State: Open,
		Cause: &rootcause.CauseRecord{Root: api, Score: 0.95}}
	assert.False(t, p.causes.said.stillHolds(p), "nothing was said yet")
	p.Digest = fingerprint(p)
	p.causes.said = saidNow(p)
	assert.True(t, p.causes.said.stillHolds(p))

	p.Root, p.Cause.Root = db, db
	assert.False(t, p.causes.said.stillHolds(p), "another root is news")
	// The move was not sent, but the fingerprint adopted it.
	p.Digest = fingerprint(p)
	p.Root, p.Cause.Root = api, api
	assert.True(t, p.causes.said.stillHolds(p))

	p.causes.said.confirmed = !p.causes.said.confirmed
	assert.False(t, p.causes.said.stillHolds(p), "a cause now known is news")
}

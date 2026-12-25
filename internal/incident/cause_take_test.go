package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

func TestSettledByCheckNeedsATieAndACheck(t *testing.T) {
	flags := inventory.CoreID(kube.KindConfigMap, "shop", "flags")
	keys := inventory.CoreID(kube.KindSecret, "shop", "keys")
	alone := func(root inventory.EntityID,
		codes ...rootcause.ProofCode) *rootcause.CauseRecord {
		c := &rootcause.CauseRecord{Root: root}
		for _, code := range codes {
			c.Proof = append(c.Proof,
				rootcause.Proof{Code: code, Supports: true})
		}
		return c
	}
	tied := alone(flags)
	tied.Rival = alone(keys)
	checked := alone(flags, explain.ProofLogNamesChange)

	assert.True(t, settledByCheck(tied, checked))
	assert.False(t, settledByCheck(nil, checked), "nothing was told")
	assert.False(t, settledByCheck(alone(flags), checked), "no tie")
	assert.False(t, settledByCheck(tied, alone(flags)), "only a re-rank")
	assert.False(t, settledByCheck(tied,
		alone(keys, explain.ProofLogNamesChange)), "another root")
}

func TestOutlivedCauseWaitsForTheFailureToGoOn(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	db := inventory.CoreID(kube.KindService, "shop", "db")
	app := inventory.CoreID(kube.KindPod, "shop", "app")
	p := &Incident{Cause: &rootcause.CauseRecord{Root: db},
		toldRootSeen: now.Add(-outliveAfter)}
	gone := placement{root: app, toldGone: true}

	assert.True(t, outlivedCause(now, p, gone))
	assert.False(t, outlivedCause(now.Add(-time.Minute), p, gone),
		"what it broke may still be coming back")
	assert.False(t, outlivedCause(now, p, placement{root: app}),
		"the root still fails")
	assert.False(t, outlivedCause(now, p, placement{root: app,
		toldGone: true, cause: p.Cause}), "a solve still names a cause")
}

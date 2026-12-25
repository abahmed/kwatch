package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A store that turns its callers away leads with that, not with its
// creation: the cause of the incident is the store itself.
func TestARefusingStoreLeadsWithTheRefusal(t *testing.T) {
	store := inventory.CoreID(kube.KindStatefulSet, "shop", "orders-db")
	var f caseFacts
	f.p.Root = store
	f.p.Cause = &rootcause.CauseRecord{Rule: explain.RuleStoreRefuses,
		Root: store, Score: .8,
		Change: &inventory.Change{Entity: store, Created: true}}
	text, ok := refusingStoreLead(f)
	assert.True(t, ok)
	assert.Contains(t, text, "because it refuses its own health check")

	f.p.Root = inventory.CoreID(kube.KindDeployment, "shop", "api")
	_, ok = refusingStoreLead(f)
	assert.False(t, ok)
}

func TestARefusingStoreIsQuoted(t *testing.T) {
	cause := rootcause.CauseRecord{Rule: explain.RuleStoreRefuses,
		SharedError: "Too many connections"}
	assert.Equal(t, `refuses its own health check too, with "Too many `+
		`connections"`, plainQuotes(causeWordsFor(&cause)))
	cause.SharedError = ""
	assert.Equal(t, "refuses its own health check with the same error",
		causeWordsFor(&cause))
}

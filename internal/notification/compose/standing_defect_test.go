package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func TestADefectAnObjectWasMadeWithBeatsItsCreation(t *testing.T) {
	service := inventory.CoreID(kube.KindService, "shop", "ads")
	var f caseFacts
	f.p.Root = inventory.CoreID(kube.KindDeployment, "shop", "front")
	change := inventory.Change{Entity: service, Created: true,
		At: writerNow}
	f.p.Cause = &rootcause.CauseRecord{Root: service, Score: .8,
		Rule: "service-protocol-mismatch", Change: &change}
	assert.Nil(t, blamedChange(f))
	assert.Contains(t, leadText(f), "service ads exposes the port over "+
		"UDP, but its callers use TCP")

	edited := change
	edited.Created = false
	f.p.Cause.Change = &edited
	assert.NotNil(t, blamedChange(f), "an edit says what to undo")

	f.p.Cause.Change = &change
	f.p.Cause.Rule = "policy-isolates-backend"
	assert.NotNil(t, blamedChange(f), "a new policy is the news")
}

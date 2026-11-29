package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// hooksCalling is an incident rooted at root whose members are webhook
// configurations, each calling the Service its name maps to, every
// one marked a leftover of root when leftover is set.
func hooksCalling(
	r *rig, root inventory.EntityID, calls map[string]string,
	leftover bool,
) Incident {
	p := Incident{ID: "x", Root: root,
		Members: map[detection.Key]detection.Finding{}}
	for hook, svc := range calls {
		id := inventory.CoreID(kube.KindValidatingHook, "", hook)
		r.observeAttrs(id, nil)
		r.relate(id, inventory.Serves,
			inventory.CoreID(kube.KindService, "gone", svc))
		f := sig(id, reasons.WebhookBackendNotFound, detection.Info)
		if leftover {
			f.Leftover = root
		}
		p.Members[f.Key()] = f
	}
	return p
}

// Webhooks of one removed controller that call two Services are not
// said to be left behind by the first one: the sentence names both.
func TestLeftoverGroupingNamesEveryServiceCalled(t *testing.T) {
	r := newRig(t, Config{})
	root := inventory.CoreID(kube.KindService, "gone", "a-svc")
	p := hooksCalling(r, root, map[string]string{
		"hook-1": "a-svc", "hook-2": "b-svc", "hook-3": "b-svc"}, true)

	g := GroupingOf(r.model, p)

	require.NotNil(t, g)
	assert.Equal(t, "Grouped because all 3 webhooks were left behind "+
		"by one removed controller, whose webhooks call services "+
		"a-svc and b-svc.", g.Text)
}

// A cause rooted at a Service is not said to be called by every member
// when some of them call another one.
func TestDependencyGroupingHoldsForEveryMember(t *testing.T) {
	r := newRig(t, Config{})
	root := inventory.CoreID(kube.KindService, "gone", "a-svc")
	p := hooksCalling(r, root, map[string]string{
		"hook-1": "a-svc", "hook-2": "b-svc"}, false)
	p.Cause = &rootcause.CauseRecord{Root: root}

	g := GroupingOf(r.model, p)

	require.NotNil(t, g)
	assert.NotContains(t, g.Text, "call service a-svc")
	assert.Equal(t, GroupedCause, g.Basis)

	p = hooksCalling(r, root, map[string]string{
		"hook-1": "a-svc", "hook-4": "a-svc"}, false)
	p.Cause = &rootcause.CauseRecord{Root: root}
	assert.Equal(t, "Grouped because both webhooks call service a-svc.",
		GroupingOf(r.model, p).Text)
}

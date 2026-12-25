package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A release whose template stops naming a Service is recorded as a
// change of the workload once the flap window passes.
func TestEndedLinksRecordsADroppedTemplateCall(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	api := inventory.CoreID(kube.KindDeployment, "shop", "api")
	svc := inventory.CoreID(kube.KindService, "shop", "service-b")
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	var links endedLinks
	observe := func(when time.Time, attrs map[string]inventory.Value) {
		_, err := links.apply(model, inventory.Observation{
			Kind: inventory.Observed, Source: kube.ObservationSource,
			At: when, Entity: api, Attributes: attrs})
		require.NoError(t, err)
	}
	observe(at, map[string]inventory.Value{
		kube.AttrTemplateCalls: inventory.Text(svc.String())})
	observe(at.Add(time.Minute), nil)

	assert.Empty(t, links.due(model, at.Add(time.Minute+30*time.Second)))
	got := links.due(model, at.Add(2*time.Minute))
	require.Len(t, got, 1)
	rel, target, ok := got[0].Change.RemovedLink()
	require.True(t, ok)
	assert.Equal(t, inventory.Calls, rel)
	assert.Equal(t, svc, target)
	assert.Equal(t, api, got[0].Entity)
}

// The loop needs a timer for the moment a dropped link is due: nothing
// else wakes it then, so the change waited for the next heartbeat and an
// unrelated wake shifted when it was recorded.
func TestEndedLinksNextDueIsWhenTheFlapWindowEnds(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	api := inventory.CoreID(kube.KindDeployment, "shop", "api")
	svc := inventory.CoreID(kube.KindService, "shop", "service-b")
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	var links endedLinks
	assert.True(t, links.nextDue().IsZero(), "nothing pending")
	for i, attrs := range []map[string]inventory.Value{
		{kube.AttrTemplateCalls: inventory.Text(svc.String())}, nil,
	} {
		_, err := links.apply(model, inventory.Observation{
			Kind: inventory.Observed, Source: kube.ObservationSource,
			At: at.Add(time.Duration(i) * time.Minute), Entity: api,
			Attributes: attrs})
		require.NoError(t, err)
	}
	assert.Equal(t, at.Add(time.Minute+kube.LinkFlapWindow),
		links.nextDue())
	require.Len(t, links.due(model, links.nextDue()), 1)
	assert.True(t, links.nextDue().IsZero(), "recorded, nothing pending")
}

// A release that drops a pod label a Service selects by takes the
// workload out from behind the Service, though neither names the other.
func TestEndedLinksRecordsADroppedPodLabel(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	web := inventory.CoreID(kube.KindDeployment, "shop", "web")
	svc := inventory.CoreID(kube.KindService, "shop", "front")
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	var links endedLinks
	observe := func(when time.Time, id inventory.EntityID,
		attribute, value string) {
		_, err := links.apply(model, inventory.Observation{
			Kind: inventory.Observed, Source: kube.ObservationSource,
			At: when, Entity: id, Attributes: map[string]inventory.Value{
				attribute: inventory.Text(value)}})
		require.NoError(t, err)
	}
	observe(at, svc, kube.AttrSelector, "tier=web")
	observe(at, web, kube.AttrTemplateLabels, "app=web,tier=web")
	observe(at.Add(time.Minute), web, kube.AttrTemplateLabels, "app=web")

	got := links.due(model, at.Add(2*time.Minute))
	require.Len(t, got, 1)
	rel, target, ok := got[0].Change.RemovedLink()
	require.True(t, ok)
	assert.Equal(t, inventory.Backs, rel)
	assert.Equal(t, svc, target)
	assert.Equal(t, web, got[0].Entity)
}

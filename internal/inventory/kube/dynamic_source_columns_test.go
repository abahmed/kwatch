package kube

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/tools/cache"
)

// readyReasons waits for an observation of the widget that carries a
// Ready condition reason, and returns it ("" on a timeout).
func (f *dynamicFixture) readyReason() string {
	key := ConditionKey("Ready") + AttrConditionReason
	timeout := time.After(5 * time.Second)
	for {
		select {
		case o := <-f.observations:
			if o.Entity.Kind != "widget" {
				continue
			}
			if v, ok := o.Attributes[key]; ok {
				return v.AsText()
			}
		case <-timeout:
			return ""
		}
	}
}

// A CRD that declares a Phase column makes a failing Phase of its
// objects a failing Ready, with no entry for the tool.
func TestDynamicSourceReadsHealthFromPrinterColumns(t *testing.T) {
	crd := widgetCRD()
	versions := crd.Object["spec"].(map[string]any)["versions"].([]any)
	versions[0].(map[string]any)["additionalPrinterColumns"] = []any{
		column("Phase", ".status.phase")}
	f := newDynamicFixtureWith(nil, crd, widget("w"))
	ctx, cancel := context.WithCancel(context.Background())
	defer f.stop(cancel)
	f.src.reconcile(ctx)
	f.waitSynced(t, ctx)
	f.src.mu.Lock()
	crdWatch := f.src.running[crdResource]
	f.src.mu.Unlock()
	require.True(t, cache.WaitForCacheSync(ctx.Done(),
		crdWatch.hasSynced))
	failing := widget("w")
	failing.Object["status"] = map[string]any{"phase": "Failed"}

	require.NoError(t, f.client.Tracker().Update(widgetGVR, failing, "ns"))

	assert.Equal(t, "Failed", f.readyReason())
	assert.NotEmpty(t, f.src.columns.lookup("example.com", "widget"))
}

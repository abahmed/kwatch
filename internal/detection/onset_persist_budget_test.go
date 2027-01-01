package detection

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The starts of raised findings (KeptSince) never take the place of a
// wait in the export: with more clocks than MaxOnsetClocks, every wait
// the export kept before kept starts existed is still there, and the
// kept starts, older though they are, come on top within their own
// budget.
func TestExportKeepsEveryWaitBesideKeptStarts(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var list []OnsetClock
	for i := range MaxOnsetClocks + 10 {
		list = append(list, OnsetClock{Entity: inventory.EntityID{
			Kind: "Pod", Namespace: "ns", Name: fmt.Sprintf("w%05d", i)},
			Key: "bad", At: start.Add(time.Duration(i) * time.Second)})
	}
	for i := range 20 {
		list = append(list, OnsetClock{Entity: inventory.EntityID{
			Kind: "Pod", Namespace: "ns", Name: fmt.Sprintf("k%05d", i)},
			Key: "since/r", At: start.Add(-time.Hour), Kept: true})
	}
	r := NewRegistry(nil)
	r.RestoreOnsets(list)

	got := r.ExportOnsets()
	waits, kept := map[string]bool{}, 0
	for _, c := range got {
		if c.Kept {
			kept++
			continue
		}
		waits[c.Entity.Name] = true
	}
	require.Equal(t, MaxOnsetClocks, len(waits))
	for i := range MaxOnsetClocks {
		assert.True(t, waits[fmt.Sprintf("w%05d", i)],
			"the oldest waits are all kept")
	}
	assert.Equal(t, 20, kept, "kept starts come on top")
}

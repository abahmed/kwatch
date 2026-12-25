package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A container that stood still most of the last five minutes is
// reported at once; one that waits as healthy ones do is not.
func TestAStalledContainerIsReported(t *testing.T) {
	for _, tt := range []struct {
		attr   string
		pct    float64
		reason string
	}{
		{kube.AttrMemoryStalledPct, 72, reasons.ContainerMemoryStalled},
		{kube.AttrDiskStalledPct, 80, reasons.ContainerDiskStalled},
		{kube.AttrMemoryStalledPct, 30, ""},
		{kube.AttrDiskStalledPct, 30, ""},
	} {
		m, id := containerWith(map[string]inventory.Value{
			tt.attr:                inventory.Number(tt.pct),
			kube.AttrMemoryWorking: inventory.Number(62 << 20),
			kube.AttrMemoryLimit:   inventory.Number(64 << 20),
		})
		e, _ := m.Entity(id)
		found := stalledFindings(detection.Context{Model: m, Now: t0}, e)
		if tt.reason == "" {
			assert.Empty(t, found, tt.attr)
			continue
		}
		require.Len(t, found, 1, tt.attr)
		assert.Equal(t, tt.reason, found[0].Reason)
		assert.Contains(t, found[0].Summary, "of the last 5 minutes")
	}
}

// Reading back what a memory limit pushed out counts as waiting for the
// disk too: one finding names what most of the waiting was for.
func TestAStallIsNamedByWhatMostOfItWaitedFor(t *testing.T) {
	for _, tt := range []struct {
		memory, disk float64
		reason       string
	}{
		{60, 80, reasons.ContainerMemoryStalled},
		{45, 64, reasons.ContainerMemoryStalled},
		{15, 90, reasons.ContainerDiskStalled},
	} {
		m, id := containerWith(map[string]inventory.Value{
			kube.AttrMemoryStalledPct: inventory.Number(tt.memory),
			kube.AttrDiskStalledPct:   inventory.Number(tt.disk),
		})
		e, _ := m.Entity(id)
		found := stalledFindings(detection.Context{Model: m, Now: t0}, e)
		require.Len(t, found, 1)
		assert.Equal(t, tt.reason, found[0].Reason)
	}
}

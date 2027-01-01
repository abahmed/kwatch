package kube

import (
	"github.com/abahmed/kwatch/internal/inventory"
)

// The memory.earlier attributes describe the run before the previous
// one. Once a container runs again after a kill, the previous run is the
// run that was killed; the earlier run says how the container ran before
// it, so one quick kill after a long, healthy run is told from a limit
// reached soon after every start.
const (
	AttrMemoryEarlierStart   = "memory.earlier.start.bytes"
	AttrMemoryEarlierPeak    = "memory.earlier.peak.bytes"
	AttrMemoryEarlierEnded   = "memory.earlier.ended"
	AttrMemoryEarlierSeconds = "memory.earlier.seconds"
)

// addEarlier writes the earlier run's attributes, when kwatch read one.
func (h *memoryHistory) addEarlier(attrs map[string]inventory.Value) {
	r := h.earlier
	if r.samples == 0 {
		return
	}
	attrs[AttrMemoryEarlierStart] = inventory.Number(r.first)
	attrs[AttrMemoryEarlierPeak] = inventory.Number(r.peak)
	attrs[AttrMemoryEarlierEnded] = inventory.Time(r.lastAt)
	attrs[AttrMemoryEarlierSeconds] = inventory.Number(
		r.lastAt.Sub(r.firstAt).Seconds())
}

package health

import (
	"sort"
	"strings"

	"github.com/abahmed/kwatch/internal/status"
)

// HeapPressureComponent is the health component shown while kwatch has
// stopped its optional watches to stay under its memory limit: degraded
// with heap_pressure. It describes the present only and never raises an
// incident.
const HeapPressureComponent = "heap-pressure"

// MemoryBase is the memory limit heap pressure is judged against: the
// Go memory limit (GOMEMLIMIT) when it is set below the container
// limit, else the container limit; 0 when neither is set.
func MemoryBase(goLimit, containerLimit int64) int64 {
	return memoryBase(goLimit, containerLimit)
}

// SetHeapShed records the resource kinds kwatch stopped watching under
// heap pressure; nil clears them.
func (h *HealthServer) SetHeapShed(kinds []string) {
	h.componentMu.Lock()
	defer h.componentMu.Unlock()
	h.heapShed = append([]string(nil), kinds...)
	sort.Strings(h.heapShed)
}

// heapShedGap is the status gap of the stopped kinds, or none.
func (h *HealthServer) heapShedGap(degraded map[string]string) []status.Gap {
	if _, ok := degraded[HeapPressureComponent]; !ok {
		return nil
	}
	h.componentMu.RLock()
	kinds := strings.Join(h.heapShed, ", ")
	h.componentMu.RUnlock()
	return []status.Gap{{
		What: "optional kinds stopped to stay under the memory " +
			"limit: " + kinds,
		Reason: "degraded (heap_pressure)",
	}}
}

package investigate

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// resourceUnits word the container resources kube stores as numbers:
// memory in bytes, CPU in millicores.
var resourceUnits = map[string]func(float64) string{
	kube.AttrMemoryReq: humanMemory, kube.AttrMemoryLimit: humanMemory,
	kube.AttrCPUReq: humanCPU, kube.AttrCPULimit: humanCPU,
	kube.AttrCPUUsageMilli: humanCPU,
}

// factText is an attribute of e as a report shows it: a resource in the
// units people read ("512 MiB", "500m CPU"), anything else as it is.
func factText(e inventory.Entity, attr string) string {
	if show, ok := resourceUnits[attr]; ok {
		if n := number(e, attr); n > 0 {
			return show(n)
		}
	}
	return textOf(e, attr)
}

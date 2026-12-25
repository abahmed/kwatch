package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A scheduled scale-up holds what it explains the way a scheduled
// scale-down does (planned_hold.go). The scale-down's hold is not
// enough on its own: kwatch often runs in the cluster that is put to
// sleep, so it goes down with its nodes, never sees the scale-down, and
// starts again with the morning's new nodes. It does see the wake-up
// then, from the nodes' creation times (kube.LatestWake), and records
// it like one seen live. The new nodes' own failures while every pod
// lands on them at once (no address left for a pod for a few minutes,
// a network plugin still starting), and the scaling side effects of the
// pods on them, are held until PlannedGrace after the wake-up is over,
// as what the scale-down explains is: what still fails then is told as
// usual, and what cleared closes without a message.

// plannedUp is the latest scale-up begun no later than plannedSlack
// after opened, with when its hold ends, if it is scheduled and the
// hold still covers opened.
func (m *Manager) plannedUp(
	opened time.Time,
) (PlannedOp, time.Time, bool) {
	h := m.plan.history
	for i := len(h) - 1; i >= 0; i-- {
		op := h[i]
		if op.Down || op.At.After(opened.Add(plannedSlack)) {
			continue
		}
		end := wakeEnd(op).Add(PlannedGrace)
		if _, ok := h.scheduled(op); !ok || !opened.Before(end) {
			return PlannedOp{}, time.Time{}, false
		}
		return op, end, true
	}
	return PlannedOp{}, time.Time{}, false
}

// plannedNode reports a node the operation removed (a scale-down) or
// added (a scale-up). A scale-up added the nodes created while it went
// on: its first and latest start are node creations or workload
// starts, so a node created in between is one of its own.
func (m *Manager) plannedNode(id inventory.EntityID, op PlannedOp) bool {
	if op.Down {
		return m.plan.down[id]
	}
	at := m.madeAt(id)
	return !at.IsZero() && !at.Before(op.At) && !at.After(lastOf(op))
}

// madeAt is when the object was created, zero when that is unknown.
func (m *Manager) madeAt(id inventory.EntityID) time.Time {
	if m.model == nil {
		return time.Time{}
	}
	created, ok := m.model.Attribute(id, kube.AttrCreated)
	if !ok {
		return time.Time{}
	}
	return created.Value.AsTime()
}

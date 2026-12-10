package pipeline

// reconcileDowntime applies pending observations, then records every tracked
// object that changed while kwatch was down as a change. It runs on the
// pipeline goroutine, so the changes are applied directly: queueing them
// through Submit could wait on a full queue only this goroutine drains.
func (e *Engine) reconcileDowntime() {
	if e.storage.reconciled {
		return
	}
	e.storage.reconciled = true
	e.announcer.collect.Startup.OpenWindow(e.deps.Clock.Now())
	e.deps.Incidents.ExtendGrace(e.deps.Clock.Now().Add(restoreGrace))
	e.deps.Incidents.SettleGrace(e.deps.Clock.Now().Add(restoreSettle))
	// Split before draining: a kind synced now has submitted its list.
	compare, carried := splitSaved(e.storage.saved, e.deps.Synced)
	e.storage.saved, e.storage.carried = nil, carried
	e.dirty = append(e.dirty, e.drain()...)
	changes := e.downtimeChanges(compare)
	e.dirty = append(e.dirty, e.applyChanges(changes)...)
	e.reportGap(changes)
}

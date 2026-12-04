package incident

import "time"

// An incident that closes or opens again without a decision sends no
// message, so the audit log, which records decisions, would never hear
// of it: an incident that had an audit line would look open forever, or
// closed while it fails again. The manager notes each such step, and the
// pipeline writes it to the audit log.

// maxLifecycleEvents bounds the steps kept until the pipeline takes
// them; past it the oldest are dropped.
const maxLifecycleEvents = 1024

// Reasons of the steps the audit log records for a close or reopen
// without a decision.
const (
	// ReasonMerged closes a settling incident merged into another.
	ReasonMerged Reason = "merged into another incident"
	// ReasonReopenedUnheard closes a reopen that recovered before its
	// "failing again" update went out.
	ReasonReopenedUnheard Reason = "reopened and recovered before " +
		"it was reported"
	// ReasonReopened opens a closed incident again.
	ReasonReopened Reason = "reopened"
)

// LifecycleEvent is a close or reopen that made no decision.
type LifecycleEvent struct {
	// Incident is the incident as of the step.
	Incident Incident
	// Reopened is a reopen; false is a close.
	Reopened bool
	// Reason says why, as the logs and the timeline say it.
	Reason Reason
	// Into is the ID of the incident a closed one moved into, if any.
	Into string
	// At is when the step was taken.
	At time.Time
}

// noteClosed records that p closed without a decision. Only an incident
// a decision was made for (Revision) has audit lines to close.
func (m *Manager) noteClosed(p *Incident, now time.Time, why Reason) {
	into := p.SupersededBy
	if into == "" && len(p.movedTo) > 0 {
		if q := m.lookup(p.movedTo[0]); q != nil && q != p {
			into = q.ID
		}
	}
	m.noteEvent(p, LifecycleEvent{Reason: why, Into: into, At: now})
}

// noteMerged records that p closed into the incident into.
func (m *Manager) noteMerged(p *Incident, now time.Time, into string) {
	m.noteEvent(p, LifecycleEvent{Reason: ReasonMerged, Into: into,
		At: now})
}

// noteReopened records that p is live again without a decision yet.
func (m *Manager) noteReopened(p *Incident, now time.Time) {
	m.noteEvent(p, LifecycleEvent{Reopened: true,
		Reason: ReasonReopened, At: now})
}

func (m *Manager) noteEvent(p *Incident, ev LifecycleEvent) {
	if p.Revision == 0 {
		return
	}
	ev.Incident = p.Snapshot()
	if len(m.events) >= maxLifecycleEvents {
		m.events = m.events[1:]
	}
	m.events = append(m.events, ev)
}

// TakeLifecycleEvents returns, once, the closes and reopens made without
// a decision since the last call, in order.
func (m *Manager) TakeLifecycleEvents() []LifecycleEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	events := m.events
	m.events = nil
	return events
}

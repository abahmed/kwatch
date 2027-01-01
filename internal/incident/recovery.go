package incident

import "time"

// Recovery is what kwatch kept of how an incident ended: the change its
// recovery followed, and whether it stayed healthy for ConfirmWindow. It
// states facts and is persisted with the record; an older record has
// none.
type Recovery struct {
	// After is the change made just before the recovery (RecoveryLead),
	// nil when there was none.
	After *RecoveredAfter `json:",omitempty"`
	// Watching marks a resolve that was a recovery, which is watched for
	// ConfirmWindow. Nothing else is confirmed: an incident kwatch
	// stopped tracking, one another took over and one whose object was
	// deleted did not recover.
	Watching bool `json:",omitempty"`
	// ConfirmedAt is when the incident had stayed healthy for
	// ConfirmWindow after it resolved; zero until then.
	ConfirmedAt time.Time `json:",omitzero"`
	// Told marks a recovery whose resolve reached chat as the
	// incident's own message, so its thread can hear the confirmation
	// (TakeConfirmed). A recovery only a digest, listing or roll-up
	// carried, or that only the pagers heard, has no thread to tell.
	Told bool `json:",omitempty"`
	// Cure is the change that ended it and what it cured (cures.go): a
	// later failure of the same kind weighs it as evidence.
	Cure *Cure `json:",omitempty"`
}

// Confirmed reports a recovery that held for ConfirmWindow.
func (r Recovery) Confirmed() bool { return !r.ConfirmedAt.IsZero() }

// recoveryOf is the Recovery of p, which resolved for why after
// recovering at recovered.
func (m *Manager) recoveryOf(
	p *Incident, recovered time.Time, why Reason,
) Recovery {
	if why == ReasonApart {
		// Nothing recovered: no change it recovered after, no watch.
		return Recovery{}
	}
	out := Recovery{
		After:    recoveredAfter(m.model, p, recovered),
		Watching: isRecovery(why),
	}
	if out.Watching {
		out.Cure = cureOf(m.model, p, recovered)
	}
	return out
}

// isRecovery reports a resolve reason that ends an incident because its
// failures cleared.
func isRecovery(why Reason) bool {
	return !StoppedTracking(why) && why != ReasonSuperseded &&
		why != ReasonDeletedWhileFailing &&
		why != ReasonRecoveredUnheard && why != ReasonApart
}

// confirmFixes marks the resolved incidents that stayed healthy for
// ConfirmWindow. A failure that came back reopened its incident (and
// cleared the recovery) before this, so only incidents that held are
// left. Resolved incidents are read newest first and the walk stops
// where they are too old to be due: a confirmation missed by the time
// the window ended is not made later.
func (m *Manager) confirmFixes(now time.Time) {
	for i := len(m.resolved.order) - 1; i >= 0; i-- {
		p := m.incidents[m.resolved.order[i]]
		if p == nil || p.State != Resolved {
			continue
		}
		age := now.Sub(p.Resolved)
		if age > 2*ConfirmWindow {
			return
		}
		if age >= ConfirmWindow && confirmable(p) {
			p.Recovery.ConfirmedAt = now
			p.note(now, "fix confirmed: healthy for "+
				windowText(ConfirmWindow))
			m.changed[p.ID] = true
			if p.Recovery.Told {
				m.confirmed = append(m.confirmed, p.ID)
			}
		}
	}
}

// confirmable reports a told recovery not confirmed yet.
func confirmable(p *Incident) bool {
	return p.Recovery.Watching && !p.Recovery.Confirmed() && !p.quiet &&
		p.CanReopen()
}

// NoteResolveTold records that the resolve of incident id reached chat
// as its own message: only such an incident tells its confirmation
// (TakeConfirmed). The record is saved with the incident, so a restart
// keeps it.
func (m *Manager) NoteResolveTold(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.incidents[id]
	if p == nil || p.State != Resolved || !p.Recovery.Watching ||
		p.Recovery.Told {
		return
	}
	p.Recovery.Told = true
	m.changed[id] = true
}

// TakeConfirmed returns, once, the told incidents whose recovery was
// confirmed since the last call. Confirmation is stamped on the record
// when it is made, so a restart never makes one twice; one lost between
// the stamp and its delivery is not made up.
func (m *Manager) TakeConfirmed() []Incident {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Incident
	for _, id := range m.confirmed {
		if p := m.incidents[id]; p != nil && p.Recovery.Confirmed() {
			out = append(out, p.Snapshot())
		}
	}
	m.confirmed = nil
	return out
}

// FixWords words the change the recovery followed, "rollback to
// revision 13", or "" when kwatch saw none close it (see fixedWhat).
func (p Incident) FixWords() string {
	what, _ := fixedWhat(&p)
	return what
}

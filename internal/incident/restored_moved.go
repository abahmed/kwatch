package incident

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
)

// A restored incident comes back without members: each finding joins
// where this session places it (persist.go). One that was a member when
// the record was saved may now be placed in another incident, as when a
// newer grouping takes the leftovers of one removed install together.
// Nothing moved it out of the restored incident, so nothing would say
// it left, and the title written for it in the earlier session would
// go on naming it. noteFormerMoved does what revise does for a member
// that moves within a session: the restored incident notes where it
// went and is titled again from the members it has now.

// indexFormer remembers the member keys a restored live incident was
// saved with, for noteFormerMoved.
func (m *Manager) indexFormer(p *Incident) {
	if p.State == Resolved {
		return
	}
	for _, key := range p.formerKeys {
		if m.formerOf == nil {
			m.formerOf = map[detection.Key][]string{}
		}
		m.formerOf[key] = append(m.formerOf[key], p.ID)
	}
}

// noteFormerMoved handles the former members of restored incidents that
// are placed again: one back in its own incident is forgotten, one in
// another incident is noted as moved, and its restored incident is
// reshaped, so its problem title is written again (noteProblem). Then
// each title written for a member another incident holds now is due
// (noteTitledMoved).
func (m *Manager) noteFormerMoved(now time.Time) {
	defer m.noteTitledMoved()
	keys := slices.Collect(maps.Keys(m.formerOf))
	slices.SortFunc(keys, func(a, b detection.Key) int {
		return cmp.Or(compareIDs(a.Entity, b.Entity),
			cmp.Compare(a.Reason, b.Reason))
	})
	for _, key := range keys {
		ids := m.formerOf[key]
		holder, placed := m.byMember[key]
		if !placed {
			continue
		}
		to := m.incidents[holder]
		for _, id := range ids {
			p := m.incidents[id]
			if id == holder || p == nil || to == nil ||
				p.State == Resolved {
				continue
			}
			p.note(now, "cause revised: "+describe(key.Entity)+
				" is now explained by "+describe(to.Root))
			p.Pending.reshaped = true
			m.changed[p.ID] = true
		}
		delete(m.formerOf, key)
	}
}

package incident

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// After a restart every finding is raised again in one evaluation,
// configuration risks (Advisory) with the failures. A risk the restored
// incident was saved with rejoins it inside the restore grace without
// a timeline note: the note of its first joining is saved, and a second
// one would read as news in the first update after the restart.

// savedAdvisoryKeys are the keys of p's risks for its record, sorted,
// at most maxSavedMembers. Like savedMembers, a restored incident with
// no live member yet keeps the risks it was saved with, so a second
// restart inside the restore grace does not forget them.
func savedAdvisoryKeys(p *Incident) []detection.Key {
	if len(p.Members) == 0 && p.restored {
		return slices.Clone(p.formerAdvisories)
	}
	var out []detection.Key
	for key, s := range p.Members {
		if s.Advisory {
			out = append(out, key)
		}
	}
	slices.SortFunc(out, func(a, b detection.Key) int {
		if c := strings.Compare(a.Entity.String(),
			b.Entity.String()); c != 0 {
			return c
		}
		return strings.Compare(a.Reason, b.Reason)
	})
	return out[:min(len(out), maxSavedMembers)]
}

// indexAdvisories remembers the risks restored incident id was saved
// with.
func (m *Manager) indexAdvisories(id string, keys []detection.Key) {
	if len(keys) == 0 {
		return
	}
	if m.rejoin.advisories == nil {
		m.rejoin.advisories = map[string][]detection.Key{}
	}
	m.rejoin.advisories[id] = slices.Clone(keys)
}

// quietAdvisory reports risk s rejoining restored incident p inside
// the restore grace as one p was saved with: it joins without a note.
func (m *Manager) quietAdvisory(
	now time.Time, p *Incident, s detection.Finding,
) bool {
	return s.Advisory && p.restored && m.inGrace(p, now) &&
		slices.Contains(m.rejoin.advisories[p.ID], s.Key())
}

// adoptAdvisories adds the active configuration risks of each changed
// incident's root to its members, when the incident has a real failure:
// the message then says what the risk cost.
func (m *Manager) adoptAdvisories(s explain.Snapshot) {
	for id := range m.changed {
		p := m.incidents[id]
		if p == nil || !hasFailingMember(p) {
			continue
		}
		for _, f := range s.Findings[p.Root] {
			key := f.Key()
			if _, ok := p.Members[key]; !f.Advisory || ok {
				continue
			}
			p.Members[key] = f
			m.byMember[key] = p.ID
		}
	}
}

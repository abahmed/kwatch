package incident

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
)

// Restate replaces the copies incidents hold of findings whose numbers
// alone moved (detection.Restated): a restart count, a pod age. It runs
// on every evaluation, without a solve, so a reminder or an update hours
// after the first look quotes the latest numbers.
func (m *Manager) Restate(findings []detection.Finding) {
	if len(findings) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, f := range findings {
		m.refreshMember(f)
	}
}

// refreshMember replaces the copy of a finding an incident holds with
// the latest one, when only its wording moved (detection.Refreshed) or
// its numbers (detection.Restated). It changes nothing else: no
// placement, no timeline event, no regrouping. A finding no incident
// holds is ignored; it is placed when it is raised or changes.
func (m *Manager) refreshMember(f detection.Finding) {
	key := f.Key()
	if p := m.incidents[m.byMember[key]]; p != nil {
		if was, held := p.Members[key]; held {
			p.Members[key] = keptMarks(was, f)
		}
	}
}

// keptMarks keeps on f the marks the incident layer gave the copy it
// replaces: the leftover mark (handlerLeftover) and the young-node fact
// (withNodeAge) last as long as the member.
func keptMarks(was, f detection.Finding) detection.Finding {
	if f.Leftover.IsZero() {
		f.Leftover = was.Leftover
	}
	for _, e := range was.Evidence {
		if e.Label == detection.EvidenceYoungNode &&
			evidenceOf(f, e.Label) == "" {
			f.Evidence = append(slices.Clone(f.Evidence), e)
		}
	}
	return f
}

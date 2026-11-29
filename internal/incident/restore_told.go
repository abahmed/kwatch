package incident

import (
	"maps"
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A restored announced incident adopts a fingerprint while its members
// come back (adoptFingerprints): the stored one may come from an older
// kwatch whose formula differed. Adopting the current fingerprint as it
// is would also swallow what changed after the restart: more workloads
// failing ("now also affecting") or a cause found. So the adopted one
// is the current incident as people heard it: only the members of the
// objects it was saved with, the impact peak and the cause as the
// record restored them.
// What else joins, or a new cause, is news and is told once the restore
// grace allows. No cause, or one that blames a change older than the
// save, is no news: the rebuilt model found again what it knew, or saw
// less. Once
// the incident decides a message of this run, the current fingerprint
// is adopted, as before.

// toldView is what a restored incident told before the restart.
type toldView struct {
	revision int
	cause    *rootcause.CauseRecord
	peak     int
	savedAt  time.Time
}

// rememberTold keeps what restored incident p told.
func (m *Manager) rememberTold(p *Incident) {
	if m.told == nil {
		m.told = map[string]toldView{}
	}
	m.told[p.ID] = toldView{revision: p.Revision, cause: p.Cause,
		peak: p.impactPeak, savedAt: lastSaved(p)}
}

// toldDigest is the fingerprint restored incident p adopts.
func (m *Manager) toldDigest(p *Incident) string {
	view, ok := m.told[p.ID]
	if !ok || view.revision != p.Revision {
		delete(m.told, p.ID)
		return adoptedFingerprint(p)
	}
	heard := *p
	heard.impactPeak, heard.Impact = view.peak, nil
	if p.causePart() != "" && !olderBlame(p.Cause, view.savedAt) {
		heard.Cause = view.cause
	}
	heard.Members = maps.Clone(p.Members)
	maps.DeleteFunc(heard.Members,
		func(key detection.Key, _ detection.Finding) bool {
			return !slices.Contains(p.formerMembers, key.Entity)
		})
	return adoptedFingerprint(&heard)
}

// olderBlame reports a cause that blames a change made before at.
func olderBlame(cause *rootcause.CauseRecord, at time.Time) bool {
	return cause != nil && cause.Change != nil && !cause.Change.At.After(at)
}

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
// objects it was saved with, without a reason of the root's own it was
// not saved with; the root reasons, the impact peak and the cause as
// the record restored them.
// What else joins, or a new cause, is news and is told once the restore
// grace allows. No cause, or one that blames a change older than the
// save, is no news: the rebuilt model found again what it knew, or saw
// less. Once
// the incident decides a message of this run, the current fingerprint
// is adopted, as before.

// toldView is what a restored incident told before the restart: with
// the record's root reasons, and its member keys in formerKeys, as the
// incident restored them, before any finding rejoined.
type toldView struct {
	revision int
	cause    *rootcause.CauseRecord
	peak     int
	savedAt  time.Time
	reasons  map[string]bool
}

// rememberTold keeps what restored incident p told.
func (m *Manager) rememberTold(p *Incident) {
	if m.told == nil {
		m.told = map[string]toldView{}
	}
	m.told[p.ID] = toldView{revision: p.Revision, cause: p.Cause,
		peak: p.impactPeak, savedAt: lastSaved(p),
		reasons: maps.Clone(p.rootReasons)}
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
	heard.Members = maps.Clone(p.Members)
	joined := false
	maps.DeleteFunc(heard.Members,
		func(key detection.Key, f detection.Finding) bool {
			told := toldMember(p, key, f)
			joined = joined || !told && !f.Advisory
			return !told
		})
	if foundSince(p, view, joined) {
		heard.Cause = view.cause
	}
	if len(view.reasons)+len(p.formerKeys) > 0 {
		heard.rootReasons = maps.Clone(p.rootReasons)
		maps.DeleteFunc(heard.rootReasons,
			func(reason string, again bool) bool {
				_, told := view.reasons[reason]
				return !told && !again
			})
	}
	return adoptedFingerprint(&heard)
}

// foundSince reports a cause of restored incident p that is news: one
// that blames no change from before the save, one a failure that joined
// since then led to, or the first answer of a thread told that no cause
// was found.
func foundSince(p *Incident, view toldView, joined bool) bool {
	if answers(p) {
		return true
	}
	return p.causePart() != "" &&
		(joined || !olderBlame(p.Cause, view.savedAt))
}

// toldMember reports a member of restored incident p that people heard
// of: one on an object p was saved with, unless it is a reason of the
// root's own that the fingerprint names (not a symptom, a risk or a
// restatement) and that p was not saved with (formerKeys), which is
// news.
func toldMember(p *Incident, key detection.Key, f detection.Finding) bool {
	if !slices.Contains(p.formerMembers, key.Entity) {
		return false
	}
	if key.Entity != p.Root || f.Symptom || f.Advisory ||
		restatedOnce(p, key.Reason) || len(p.formerKeys) == 0 {
		return true
	}
	return slices.Contains(p.formerKeys, key)
}

// olderBlame reports a cause that blames a change made before at.
func olderBlame(cause *rootcause.CauseRecord, at time.Time) bool {
	return cause != nil && cause.Change != nil && !cause.Change.At.After(at)
}

// adoptFingerprints stores the told fingerprint (restore_told.go) of
// each restored announced incident whose members are back, before Tick
// compares fingerprints. The stored one may come from an older kwatch
// whose formula or fields differed; comparing it would send an update
// about nothing after every upgrade. Members keep re-attaching during the
// restore grace, so the fingerprint is adopted on every tick until the
// grace is over, and then once more when the incident has members, or
// until the incident decides a message of this run. Resolved and
// forgotten incidents leave the list.
func (m *Manager) adoptFingerprints(now time.Time) {
	if len(m.refingerprint) == 0 {
		return
	}
	kept := m.refingerprint[:0]
	for _, id := range m.refingerprint {
		p := m.incidents[id]
		if p == nil || !wasAnnounced(p) {
			continue
		}
		if len(p.Members) == 0 {
			kept = append(kept, id)
			continue
		}
		if m.toldThisRun(p) {
			// The message of this run set its fingerprint (decide);
			// adopting again would swallow the news that came since.
			continue
		}
		p.Digest = m.toldDigest(p)
		if !p.causes.known {
			p.causes.record(p.causePart())
		}
		if m.inGrace(p, now) {
			kept = append(kept, id)
		}
	}
	m.refingerprint = kept
}

// adoptedFingerprint fingerprints a recovering incident as open: members
// are back, so it reopens without a decision, and a digest that kept the
// recovering state would read as a change on the next tick.
func adoptedFingerprint(p *Incident) string {
	adopted := *p
	if told := toldTier(p); adopted.Tier > told {
		// A tier rise since people last heard is news, not a formula
		// change: the fingerprint keeps the old tier so the next tick
		// tells the rise (a page above all).
		adopted.Tier = told
	}
	if adopted.State == Recovering {
		adopted.State = Open
	}
	return fingerprint(&adopted)
}

// toldThisRun reports a restored incident that decided a message since
// it was restored: people heard its current story from this run.
func (m *Manager) toldThisRun(p *Incident) bool {
	view, ok := m.told[p.ID]
	if ok && view.revision != p.Revision {
		delete(m.told, p.ID)
		return true
	}
	return false
}

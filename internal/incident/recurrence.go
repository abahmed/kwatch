package incident

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// Recurrence memory limits. Occurrences older than RecurrenceWindow are
// dropped when state is written and restored, and the state keeps at
// most MaxOccurrences of them across all incidents, oldest evicted
// first.
const (
	RecurrenceDays   = 30
	RecurrenceWindow = RecurrenceDays * 24 * time.Hour
	MaxOccurrences   = 500
	maxFixWhat       = 80
)

// LastFix is the change kwatch saw close the latest earlier occurrence.
type LastFix struct {
	What  string
	Actor string
	At    time.Time
}

// Recurrence is what kwatch remembers of earlier occurrences of an
// incident's failure within RecurrenceWindow. Past facts only.
type Recurrence struct {
	// Count excludes the incident itself.
	Count   int
	LastFix *LastFix
}

// FingerprintOf is the short stored identity of a failure: the root,
// what its cause was blamed on (a Trigger word, or empty) and the
// failure mode. It is stored, never shown.
func FingerprintOf(
	root inventory.EntityID, trigger string, mode detection.Mode,
) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%s|%s|%s",
		root.Kind, root.Namespace, root.Name, trigger, mode)))
	return hex.EncodeToString(sum[:6])
}

// RecurrenceAt counts the earlier occurrences that were told of, that
// resolved in the 30 days before now and failed the way p fails. It is
// empty for a first occurrence and inside a "failing again" run, where
// the shorter window already says it.
func (p Incident) RecurrenceAt(now time.Time) Recurrence {
	if p.RepeatCount > 0 {
		return Recurrence{}
	}
	if run, _ := repeatRun(&p, p.Opened); run > 0 {
		return Recurrence{}
	}
	var out Recurrence
	var last *Occurrence
	for i := range p.History {
		o := &p.History[i]
		if !o.Told() || o.Resolved.IsZero() ||
			now.Sub(o.Resolved) > RecurrenceWindow ||
			!sameFailure(&p, *o) {
			continue
		}
		out.Count++
		if last == nil || !o.Resolved.Before(last.Resolved) {
			last = o
		}
	}
	if last != nil && last.FixWhat != "" {
		out.LastFix = &LastFix{What: last.FixWhat,
			Actor: last.FixBy, At: last.Resolved}
	}
	return out
}

// Sentence words the recurrence: "Seen 3 times in the last 30 days.
// Last fixed by alice, rollback to revision 13 (2d ago)." Empty for a
// first occurrence. The fix is told only when withFix is set.
func (r Recurrence) Sentence(now time.Time, withFix bool) string {
	if r.Count < 1 {
		return ""
	}
	seen := "Seen once"
	if r.Count > 1 {
		seen = fmt.Sprintf("Seen %d times", r.Count)
	}
	out := seen + " in the last 30 days."
	if f := r.LastFix; withFix && f != nil {
		by := f.What
		if f.Actor != "" {
			by = f.Actor + ", " + by
		}
		out += " Last fixed by " + by + " (" + ageText(now, f.At) + ")."
	}
	return out
}

// ageText words how long ago at was: "5h ago", "2d ago".
func ageText(now, at time.Time) string {
	d := now.Sub(at)
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
	case d >= time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	case d >= time.Minute:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	}
	return "just now"
}

// fixedWhat words how an observed change closed p, or "" when kwatch
// saw no change close it: a fix is never claimed without one.
func fixedWhat(p *Incident) (what, actor string) {
	c := p.FixedBy
	if after := p.Recovery.After; after != nil &&
		(c == nil || p.Fix == FixChange || p.Fix == FixNone) {
		// A deploy, or a change to what the failing object depends on,
		// is told in its own words; the generic "change" and the
		// silence of a root that did not change are not.
		return clip(after.What, maxFixWhat), actorOf(c)
	}
	switch p.Fix {
	case FixRollback, FixConfig, FixNodeReplaced, FixChange:
	default:
		return "", ""
	}
	if c == nil {
		return "", ""
	}
	what = string(p.Fix)
	if p.Fix == FixRollback && c.Revision != "" {
		what += " to revision " + c.Revision
	}
	return clip(what, maxFixWhat), clip(c.Actor, maxFixWhat)
}

// actorOf is who made c, or "" without one.
func actorOf(c *inventory.Change) string {
	if c == nil {
		return ""
	}
	return clip(c.Actor, maxFixWhat)
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// TrimHistory drops earlier occurrences older than RecurrenceWindow
// from records and keeps at most MaxOccurrences across all of them,
// evicting the oldest first. The result shares no history with records.
func TrimHistory(records []Record, now time.Time) []Record {
	out := make([]Record, len(records))
	type ref struct {
		rec, idx int
		at       time.Time
	}
	var refs []ref
	for i, r := range records {
		out[i] = r
		out[i].History = nil
		for _, o := range r.History {
			if now.Sub(o.Resolved) <= RecurrenceWindow {
				out[i].History = append(out[i].History, o)
				refs = append(refs, ref{i, len(out[i].History) - 1,
					o.Resolved})
			}
		}
	}
	if len(refs) <= MaxOccurrences {
		return out
	}
	sort.SliceStable(refs, func(a, b int) bool {
		return refs[a].at.After(refs[b].at)
	})
	keep := map[[2]int]bool{}
	for _, r := range refs[:MaxOccurrences] {
		keep[[2]int{r.rec, r.idx}] = true
	}
	for i := range out {
		var kept []Occurrence
		for j, o := range out[i].History {
			if keep[[2]int{i, j}] {
				kept = append(kept, o)
			}
		}
		out[i].History = kept
	}
	return out
}

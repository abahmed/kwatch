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
	// Undone is the change that put back what this one replaced, before
	// the failure came back. Nil when none is known.
	Undone *inventory.Change
}

// Recurrence is what kwatch remembers of earlier occurrences of an
// incident's failure within RecurrenceWindow. Past facts only.
type Recurrence struct {
	// Count excludes the incident itself.
	Count   int
	LastFix *LastFix
	// SameErrorAt is when the latest of them began, when it left the
	// same error; zero when it did not or an error is unknown.
	SameErrorAt time.Time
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
	if last == nil {
		return out
	}
	out.SameErrorAt = p.sameErrorAt(*last)
	if last.FixWhat != "" {
		out.LastFix = &LastFix{What: last.FixWhat, Actor: last.FixBy,
			At: last.Resolved, Undone: p.undoneBy(*last)}
	}
	return out
}

// Sentence words the recurrence: "Seen 3 times in the last 30 days, last
// on 12 Dec with the same error. Last recovered after a rollback to
// revision 13 by alice (2d ago); bob undid it at 14:05 UTC." It says what
// came before the recovery, not that it was the cure. Empty for a first
// occurrence.
func (r Recurrence) Sentence(now time.Time) string {
	if r.Count < 1 {
		return ""
	}
	seen := "Seen once"
	if r.Count > 1 {
		seen = fmt.Sprintf("Seen %d times", r.Count)
	}
	out := seen + " in the last 30 days"
	if !r.SameErrorAt.IsZero() {
		out += ", last on " + r.SameErrorAt.UTC().Format("2 Jan") +
			" with the same error"
	}
	out += "."
	if f := r.LastFix; f != nil {
		out += " Last recovered after " + withArticle(f.What)
		if f.Actor != "" {
			out += " by " + f.Actor
		}
		out += " (" + ageText(now, f.At) + ")" + undoneWords(now, f.Undone) + "."
	}
	return out
}

// withArticle words a FixWhat to read after "after".
func withArticle(what string) string {
	switch {
	case what == string(FixNodeReplaced):
		return "its node was replaced"
	case strings.HasPrefix(what, "deploy "),
		strings.HasPrefix(what, "creation "),
		strings.HasPrefix(what, "deletion "):
		return "the " + what
	}
	return "a " + what
}

// undoneWords follow the words of a change that c undid: "; bob undid it
// at 14:05 UTC". Empty without one.
func undoneWords(now time.Time, c *inventory.Change) string {
	if c == nil {
		return ""
	}
	at := " " + MomentWords(now, c.At)
	if c.Actor == "" {
		return "; it was undone" + at
	}
	return "; " + c.Actor + " undid it" + at
}

// MomentWords says when at was to a reader at now: "at 14:05 UTC", or "on
// 12 Dec at 14:05 UTC" when that was another day.
func MomentWords(now, at time.Time) string {
	now, at = now.UTC(), at.UTC()
	words := "at " + at.Format("15:04") + " UTC"
	if now.Format(time.DateOnly) != at.Format(time.DateOnly) {
		words = "on " + at.Format("2 Jan") + " " + words
	}
	return words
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

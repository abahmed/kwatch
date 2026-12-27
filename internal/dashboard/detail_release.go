package dashboard

import (
	"time"

	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/release"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ReleaseCause is the release linked to an incident: what changed,
// how it went and how to undo it. The dashboard only shows it; the
// command is for the person to run.
type ReleaseCause struct {
	release.Record
	// RolloutSeconds is how long the rollout took, once it finished.
	RolloutSeconds *float64 `json:"rolloutSeconds,omitempty"`
	Undo           UndoStep `json:"undo"`
	// Newest says no later release of the workload exists.
	Newest bool `json:"newest"`
	// Links lead to where the release came from (source_links.go).
	Links []format.SourceLink `json:"links,omitempty"`
}

// UndoStep is how to undo a release: a text and, when one does it, the
// command.
type UndoStep struct {
	Text     string `json:"text"`
	Command  string `json:"command,omitempty"`
	Mutating bool   `json:"mutating,omitempty"`
}

// ReleaseSummary is the Overview's line about the last 24 hours.
type ReleaseSummary struct {
	Total int `json:"total"`
	Bad   int `json:"bad"`
	// BadIncidents are the issues the releases that went wrong
	// caused, for the link from "went wrong".
	BadIncidents []string `json:"badIncidents"`
	// Wrong lists the releases that went wrong, newest first, so one
	// that opened no issue (a regression) is still seen. Incident is
	// empty for it.
	Wrong []WrongRelease `json:"wrong"`
	// WindowHours is the window counted (releaseWindow), and
	// MatchMinutes how long after a release an issue on its workload
	// is linked to it (release_issues.go).
	WindowHours  int `json:"windowHours,omitempty"`
	MatchMinutes int `json:"matchMinutes,omitempty"`
}

// maxWrong bounds Wrong.
const maxWrong = 5

// WrongRelease is a release that went wrong, in brief.
type WrongRelease struct {
	ID        string          `json:"id"`
	Kind      string          `json:"kind"`
	Namespace string          `json:"namespace"`
	Name      string          `json:"name"`
	At        time.Time       `json:"at"`
	Verdict   release.Verdict `json:"verdict"`
	Incident  string          `json:"incident,omitempty"`
	// Issue is the issue it opened, resolved or not: Incident, else
	// one on the workload that opened just after (release_issues.go).
	Issue *SimilarRef `json:"issue,omitempty"`
}

// releaseWindow is the window of the Overview's line.
const releaseWindow = 24 * time.Hour

// releaseBookSnapshot is a copy of the book, without its detail when
// the change history is off: a book kept from a run that had it
// serves none of it.
func (s *Server) releaseBookSnapshot() (release.Book, bool) {
	book := s.sources.releases.Load()
	if book == nil {
		return release.Book{}, false
	}
	snap := book.snapshot()
	if !s.opts.ChangeHistory {
		stripDetail(&snap)
	}
	return snap, true
}

// releaseFor is the release that caused the incident, or nil. A release
// that rolled out after the incident started cannot have caused it.
func (s *Server) releaseFor(
	id string, opened time.Time, cause *rootcause.CauseRecord,
) *ReleaseCause {
	snap, ok := s.releaseBookSnapshot()
	if !ok {
		return nil
	}
	r := releaseOf(snap, id, cause)
	if r == nil || (!opened.IsZero() && r.At.After(opened.Add(releaseSlack))) {
		return nil
	}
	return r
}

// releaseSlack is how far after an incident's start a release may be
// stamped and still count: the two are noticed on different ticks.
const releaseSlack = time.Minute

// releaseOf finds the newest release of b linked to incident id; cause
// is the incident's, which decides whether an undo is offered.
func releaseOf(
	b release.Book, id string, cause *rootcause.CauseRecord,
) *ReleaseCause {
	newest := newestReleases(b)
	var best *release.Record
	for i := range b.Records {
		r := &b.Records[i]
		if r.Incident == id && (best == nil || r.At.After(best.At)) {
			best = r
		}
	}
	if best == nil {
		return nil
	}
	c := releaseCause(*best, newest[workloadKey(*best)].Equal(best.At),
		cause)
	return &c
}

// summarizeReleases counts the releases since from and the issues the
// bad ones caused.
func summarizeReleases(b release.Book, from time.Time) *ReleaseSummary {
	out := &ReleaseSummary{BadIncidents: []string{},
		Wrong: []WrongRelease{}}
	for _, r := range b.Records {
		if r.At.Before(from) {
			continue
		}
		out.Total++
		if !r.Verdict.Bad() {
			continue
		}
		out.Bad++
		if len(out.Wrong) < maxWrong {
			out.Wrong = append(out.Wrong, WrongRelease{ID: r.ID,
				Kind: r.Kind, Namespace: r.Namespace, Name: r.Name,
				At: r.At, Verdict: r.Verdict, Incident: r.Incident})
		}
		if r.Incident != "" {
			out.BadIncidents = append(out.BadIncidents, r.Incident)
		}
	}
	return out
}

// stripDetail drops every release's health comparison and error line.
func stripDetail(b *release.Book) {
	for i := range b.Records {
		b.Records[i].Detail = nil
	}
}

// workloadKey names a release's workload.
func workloadKey(r release.Record) string {
	return r.Kind + "/" + r.Namespace + "/" + r.Name
}

// newestReleases is the start of each workload's newest release.
func newestReleases(b release.Book) map[string]time.Time {
	out := map[string]time.Time{}
	for _, r := range b.Records {
		if key := workloadKey(r); r.At.After(out[key]) {
			out[key] = r.At
		}
	}
	return out
}

// releaseCause is r for the page. Only the workload's newest release
// offers an undo command: a rollback goes back one revision from what
// runs now, so on an older release it would bring back the newer one
// (or the bad release a rollback replaced). The undo itself follows
// the message's rules (undoFor).
func releaseCause(
	r release.Record, newest bool, cause *rootcause.CauseRecord,
) ReleaseCause {
	u, revision := undoFor(r, cause)
	r.Revision = revision
	if !newest && u.Command != "" {
		u = release.Undo{Text: "A newer release of this workload came " +
			"after this one: undo from the newest release"}
	}
	item := ReleaseCause{Record: r, Newest: newest,
		Undo: UndoStep{Text: u.Text, Command: u.Command,
			Mutating: u.Mutating}}
	if !r.RolledOut.IsZero() && !r.RolledOut.Before(r.At) {
		took := r.RolledOut.Sub(r.At).Seconds()
		item.RolloutSeconds = &took
	}
	return item
}

// wrongReleaseIssues is the IDs of the issues that releases of the last
// 24 hours that went wrong caused (?release=bad).
func (s *Server) wrongReleaseIssues(now time.Time) map[string]bool {
	out := map[string]bool{}
	if snap, ok := s.releaseBookSnapshot(); ok {
		for _, r := range snap.Records {
			if r.Verdict.Bad() && r.Incident != "" &&
				!r.At.Before(now.Add(-releaseWindow)) {
				out[r.Incident] = true
			}
		}
	}
	return out
}

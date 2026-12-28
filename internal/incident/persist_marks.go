package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Marks are small facts about an incident that must survive a restart.
// They are saved with its record (Record embeds them, so each is a
// field of the saved record) and restored as they were. A record from
// before a mark existed restores without it.
type Marks struct {
	// ScaleHeldUntil is when the scaling hold of a settling incident
	// ends (scale_hold.go). The wave that held it is not saved, so
	// after a restart this is all that keeps the hold: without it the
	// held page would go out at once. Zero when it is not held.
	ScaleHeldUntil time.Time `json:",omitzero"`
	// Rose says a finding of the incident was low and old, then got
	// worse (old_problem.go). The incident is not lowered for its age
	// again, in this run or the next.
	Rose bool `json:",omitempty"`
	// PagedBelowPage and PageRaised track a page that rose after the
	// pagers heard the incident below the page tier (page_raise.go).
	PagedBelowPage bool `json:",omitempty"`
	PageRaised     bool `json:",omitempty"`
	// Introduced says the incident's one introduction was decided
	// (introduce.go): it is never introduced again, after a restart
	// or a reopening either.
	Introduced bool `json:",omitempty"`
	// SaidDigest is the fingerprint of the last message of the
	// incident's own that reached chat (NoteSaid).
	SaidDigest string `json:",omitempty"`
	// NewsAt is when the incident last had news: an update other than
	// a reminder, an introduction or a lowered tier, or a reopening
	// (reminder_backoff.go). Zero in older records and before any.
	NewsAt time.Time `json:",omitzero"`
	// PageEased is what the failure of a page lowered for being
	// unchanged looked like then (page_unchanged.go): it stays a
	// notification while the failure is the same. Empty when it was
	// not lowered, and in older records.
	PageEased string `json:",omitempty"`
	// Reported is how many of the saved timeline's first lines the
	// last delivered message covered (report.go), so the first update
	// after a restart tells what is new since then, not only what the
	// latest evaluation noted. Zero when unknown, before any message
	// and in older records. Set only on the saved record.
	Reported int `json:",omitempty"`
	// Returns counts the returns of the failure inside the resolve
	// hold since ReturnsSince; ReturnsSaid is when the digest last
	// told such a count (held_returns.go). Zero in older records.
	Returns      int       `json:",omitempty"`
	ReturnsSince time.Time `json:",omitzero"`
	ReturnsSaid  time.Time `json:",omitzero"`
	// Failures are how the containers failed before the latest fix
	// attempt (fix_outcome.go): modes, and hashes of errors. Empty in
	// older records, which tell no new failure.
	Failures []string `json:",omitempty"`
	// Errors are hashes of the errors the containers left
	// (past_error.go), Reached the workloads that failed during the
	// incident (recovered_parts.go). Empty in older records.
	Errors  []string             `json:",omitempty"`
	Reached []inventory.EntityID `json:",omitempty"`
}

// savedMarks are p's marks as its record keeps them.
func savedMarks(p Incident) Marks {
	marks := p.marks
	marks.Reported = 0
	if n, known := p.sent.reported(len(p.Timeline)); known {
		marks.Reported = n
	}
	return marks
}

// restoredSent is the sent mark of a restored record: what its last
// delivered message covered, when the record says.
func restoredSent(r Record) sentMark {
	mark := restoredMark(len(r.Timeline), r.heard())
	if n := r.Reported; n > 0 && n <= len(r.Timeline) {
		mark.covered, mark.pending, mark.before = n, n, n
		mark.carried, mark.carriedBefore = true, true
	}
	return mark
}

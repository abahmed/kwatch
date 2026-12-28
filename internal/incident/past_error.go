package incident

import (
	"slices"
	"time"
)

// maxErrorMarks bounds the errors an incident, and each occurrence it
// becomes, remembers.
const maxErrorMarks = 8

// noteErrors remembers the errors p's containers left, so the next
// occurrence can say whether it is the same one.
func (p *Incident) noteErrors() {
	marks := p.marks.Errors
	for _, f := range p.failingContainers() {
		said := failureError(f)
		if said == "" || slices.Contains(marks, said) {
			continue
		}
		marks = append(slices.Clone(marks), said)
	}
	p.marks.Errors = marks[max(0, len(marks)-maxErrorMarks):]
}

// sameErrorAt is when the earlier occurrence o began, when it left an
// error p leaves too; zero when it did not or either error is unknown.
func (p Incident) sameErrorAt(o Occurrence) time.Time {
	for _, said := range p.marks.Errors {
		if slices.Contains(o.Errors, said) {
			return o.Opened
		}
	}
	return time.Time{}
}

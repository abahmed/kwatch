package incident

import (
	"maps"
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// maxErrorMarks bounds the errors an incident, and each occurrence it
// becomes, remembers. maxErrorReads bounds the texts normalised in one
// look: thousands of pods may fail at once, and the rest are read in the
// next looks while there is room.
const (
	maxErrorMarks = 8
	maxErrorReads = 32
)

// noteErrors remembers the errors p's containers left, so the next
// occurrence can say whether it is the same one. It stops at
// maxErrorMarks: the marks are saved, so they must not change on every
// look. A text is normalised once.
func (p *Incident) noteErrors() {
	if len(p.marks.Errors) >= maxErrorMarks {
		return
	}
	marks := slices.Clone(p.marks.Errors)
	for _, text := range p.unreadErrors() {
		if p.Pending.errorsRead == nil {
			p.Pending.errorsRead = map[string]struct{}{}
		}
		p.Pending.errorsRead[text] = struct{}{}
		said := errorMarkOf(text)
		if said == "" || slices.Contains(marks, said) {
			continue
		}
		if marks = append(marks, said); len(marks) == maxErrorMarks {
			// Nothing more is read, so nothing need be remembered.
			p.Pending.errorsRead = nil
			break
		}
	}
	p.marks.Errors = marks
}

// maxErrorTexts bounds the texts remembered as read. Past it nothing more
// is read: that many texts gave fewer than maxErrorMarks errors.
const maxErrorTexts = 512

// unreadErrors are the first error texts p's containers left that were not
// read yet, sorted, at most maxErrorReads.
func (p *Incident) unreadErrors() []string {
	read := p.Pending.errorsRead
	if len(read) >= maxErrorTexts {
		return nil
	}
	found := map[string]struct{}{}
	for key, f := range p.Members {
		if key.Entity.Kind != kube.KindContainer || f.Advisory {
			continue
		}
		text := errorText(f)
		if _, done := read[text]; !done && text != "" {
			found[text] = struct{}{}
		}
	}
	texts := slices.Sorted(maps.Keys(found))
	return texts[:min(len(texts), maxErrorReads)]
}

// forgetFailures drops what p remembers of its failures when it starts
// over: a new occurrence has its own.
func (p *Incident) forgetFailures() {
	p.marks.Failures, p.marks.Errors, p.marks.Reached = nil, nil, nil
	p.Pending.errorsRead = nil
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

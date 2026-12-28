package incident

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// What a fix attempt changed. An attempt that leaves the incident failing
// as before is no news: whoever made it sees that, and the reminder says
// it when it is due. A failure the incident did not have before the
// attempt is news, and the one update after FixWatch says it.

// Failure marks: a container's mode, and the error it left, hashed so
// that the record keeps no text of the application.
const (
	modeMark  = "mode:"
	errorMark = "error:"
)

// maxFailureMarks bounds the marks an incident keeps.
const maxFailureMarks = 24

// failureError is the mark of the error a container left. Empty when it
// left none that tells one failure from another.
func failureError(f detection.Finding) string {
	return errorMarkOf(errorText(f))
}

// errorText is the error a container left, as its log or its termination
// message has it. Empty without one.
func errorText(f detection.Finding) string {
	for _, e := range f.Evidence {
		if e.Label == detection.EvidenceError {
			return e.Value
		}
	}
	return ""
}

// errorMarkOf normalises an error, so that the same error of another pod
// reads the same, and hashes it. Empty for one that says nothing of its
// own.
func errorMarkOf(text string) string {
	if text == "" || kube.IsRuntimeLogFailure(text) {
		return ""
	}
	signature := format.Signature(text)
	if format.IsGenericSignature(signature) {
		return ""
	}
	return errorMark + causeHash(signature)
}

// noteFailures remembers how p's containers failed before the fix attempt
// change. What began after it is left out: the change and the first crash
// of its pods may be seen together.
func (p *Incident) noteFailures(change inventory.Change) {
	marks := slices.Clone(p.marks.Failures)
	for _, f := range p.failingContainers() {
		if beganAfter(f, change) {
			continue
		}
		found := []string{modeMark + string(f.Mode.Family())}
		if said := failureError(f); said != "" {
			found = append(found, said)
		}
		for _, mark := range found {
			if !slices.Contains(marks, mark) {
				marks = append(marks, mark)
			}
		}
	}
	p.marks.Failures = marks[max(0, len(marks)-maxFailureMarks):]
}

// failingContainers are p's failing containers, in a stable order.
func (p *Incident) failingContainers() []detection.Finding {
	var out []detection.Finding
	for key, f := range p.Members {
		if key.Entity.Kind == kube.KindContainer && !f.Advisory {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b detection.Finding) int {
		if c := compareIDs(a.Entity, b.Entity); c != 0 {
			return c
		}
		return strings.Compare(a.Reason, b.Reason)
	})
	return out
}

// newFailure is a failure that p's containers did not have before its fix
// attempt, or nil. After a rollout only what began after it counts: an
// old pod whose log is read late fails as it did before.
func (p *Incident) newFailure() *detection.Finding {
	if p.Attempt == nil {
		return nil
	}
	for _, f := range p.failingContainers() {
		if IsWorkload(p.Attempt.Entity.Kind) && !f.Since.IsZero() &&
			!beganAfter(f, *p.Attempt) {
			continue
		}
		if p.failsAnew(f) {
			return &f
		}
	}
	return nil
}

// attemptSettling reports changes that a fix attempt which failed as
// before still makes on its own for another FixWatch: its rollout misses
// its deadline (ten minutes by default), or the cause moves to the
// attempt itself. Nobody is worse off than they were told. A new failure,
// one outside the workload, or a higher tier is news as ever.
func (m *Manager) attemptSettling(p *Incident, now time.Time) bool {
	return p.AttemptFailed() &&
		now.Before(p.Attempt.At.Add(2*FixWatch)) &&
		p.newFailure() == nil && m.attemptNewsOnly(p)
}

// beganAfter reports a failure that is known to have begun once change was
// made.
func beganAfter(f detection.Finding, change inventory.Change) bool {
	return !f.Since.IsZero() && !f.Since.Before(change.At)
}

// failsAnew reports a failure unlike those noted before the attempt: an
// error never seen, or, without one to compare, a crash or a failed image
// pull where there was none.
func (p *Incident) failsAnew(f detection.Finding) bool {
	before := p.marks.Failures
	if len(before) == 0 {
		// Nothing to compare with: an older record, or nothing seen.
		return false
	}
	said := failureError(f)
	if said != "" && slices.Contains(before, said) {
		return false
	}
	if said != "" && slices.ContainsFunc(before, func(mark string) bool {
		return strings.HasPrefix(mark, errorMark)
	}) {
		return true
	}
	return (f.Mode.CrashLoops() || f.Mode.Within(detection.ModeImagePull)) &&
		!slices.Contains(before, modeMark+string(f.Mode.Family()))
}

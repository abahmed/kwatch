package inventory

import "time"

// DefaultMaxNotesPerEntity bounds the notes kept for one entity.
const DefaultMaxNotesPerEntity = 16

// Note is an occurrence reported about an entity, such as a Kubernetes
// Warning event. Notes are evidence: they explain what an entity went
// through even after the event object itself expired.
type Note struct {
	// At is when the occurrence was last seen.
	At time.Time
	// FirstSeen is when it was first seen. A repeated note keeps the
	// first time of the note it replaces.
	FirstSeen time.Time
	Source    string
	Reason    string
	Message   string
	Count     int
	Warning   bool
	// UID is the UID of the object the note is about. A note whose UID
	// differs from its entity's current UID belongs to an older object
	// that had the same name, and is not evidence about this one.
	UID string
	// Topic tells apart notes of one source and reason that report
	// different things about the same object, such as its readiness
	// and liveness probes: each topic keeps its own message and count.
	// Empty for a reason that has one topic.
	Topic string
	// Origin names the report the note came from, such as the Event
	// object. Notes of one source, reason and UID with different origins
	// add their counts; the same origin again replaces its own count.
	Origin string
	// Refusal is the registry's own words when the note is a failed
	// image pull the registry refused, such as "unauthorized:
	// authentication required". Message is cut to a bounded length and
	// the refusal comes last, so it is kept apart.
	Refusal string
	// Recent lists the reports behind Count with when each was last
	// seen, oldest first and bounded by maxNoteOrigins, so a reader can
	// count what happened inside a window. Treat it as read-only.
	Recent []Occurrence
}

// Occurrence is one report behind a note: one Event object, or a note
// without an origin counting up. At and Count are its latest sighting.
type Occurrence struct {
	At    time.Time
	Count int
	// First is the report's first sighting and Steps some of the later
	// ones before the latest, oldest first (note_tally.go): what a count
	// inside a window starts from. Treat them as read-only.
	First Sighting
	Steps []Sighting
}

// maxNoteOrigins bounds the origins remembered for one note.
const maxNoteOrigins = 32

// noteKey identifies the notes that merge into one.
type noteKey struct{ source, reason, topic, uid string }

// originCount is what one origin contributed to a note.
type originCount struct {
	origin string
	seen   Occurrence
}

// addOrigin records the sighting of origin among parts, newest last,
// and returns the new parts and their total count.
func addOrigin(
	parts []originCount, origin string, seen Sighting,
) ([]originCount, int) {
	kept := parts[:0:0]
	part := originCount{origin, newOccurrence(seen)}
	for _, old := range parts {
		if old.origin != origin {
			kept = append(kept, old)
			continue
		}
		part.seen = counted(old.seen, seen)
	}
	kept = append(kept, part)
	if over := len(kept) - maxNoteOrigins; over > 0 {
		kept = kept[over:]
	}
	total := 0
	for _, part := range kept {
		total += part.seen.Count
	}
	return kept, total
}

// counted is o after the sighting s of the same report: o last seen
// later when s adds nothing, o counting up when s counts more, and a
// new report when s counts less.
func counted(o Occurrence, s Sighting) Occurrence {
	switch {
	case s.Count == o.Count:
		if s.At.After(o.At) {
			o.At = s.At
		}
		return o
	case s.Count > o.Count:
		return o.seenAgain(s)
	}
	return newOccurrence(s)
}

// earliest returns the earlier non-zero time of a and b.
func earliest(a, b time.Time) time.Time {
	if a.IsZero() || (!b.IsZero() && b.Before(a)) {
		return b
	}
	return a
}

// occurrences lists the parts as a note's Recent.
func occurrences(parts []originCount) []Occurrence {
	out := make([]Occurrence, 0, len(parts))
	for _, part := range parts {
		out = append(out, part.seen)
	}
	return out
}

// sighted returns recent with one more sighting, in a new slice: readers
// of the model hold the old one. A higher count than the latest sighting
// is that same Event counting up, so it carries the latest one on. A
// sighting already listed with the same time and count is the same
// delivery again (a re-list, a retry) and adds nothing.
func sighted(recent []Occurrence, seen Sighting) []Occurrence {
	for _, old := range recent {
		if old.At.Equal(seen.At) && old.Count == seen.Count {
			return recent
		}
	}
	next := newOccurrence(seen)
	if n := len(recent); n > 0 && seen.Count > recent[n-1].Count {
		next = recent[n-1].seenAgain(seen)
		recent = recent[:n-1]
	}
	if over := len(recent) + 1 - maxNoteOrigins; over > 0 {
		recent = recent[over:]
	}
	return append(recent[:len(recent):len(recent)], next)
}

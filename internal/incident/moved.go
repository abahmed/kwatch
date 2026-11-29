package incident

// maxMovedFrom bounds Moved.From: a story that keeps absorbing others
// lists only the latest ones.
const maxMovedFrom = 10

// Moved links an incident with the ones it was moved into or that were
// moved into it, for the dashboard. Only moves people were told about are
// kept: the closing "Moved" message was decided. A quiet supersede (the
// same story under another root, closed without a message) is not one.
// Persisted, so the links survive a restart.
type Moved struct {
	// Into is the ID of the incident this one was moved into.
	Into string
	// From lists the IDs of the earlier incidents moved into this one,
	// oldest first, at most maxMovedFrom.
	From []string
	// IntoReach is where people find the incident of Into, so the
	// closing "Moved" message of a chat thread can point there. Not
	// persisted: that message is written at once.
	IntoReach MovedReach
}

// MovedReach is where people find the incident a closed one moved
// into.
type MovedReach uint8

const (
	// ReachChat is an incident the chat has a message of, or will have
	// one at its tier. The zero value, so an unknown target reads as
	// before.
	ReachChat MovedReach = iota
	// ReachSummary is one only the daily summary lists: no alert.
	ReachSummary
	// ReachNone is one nothing lists.
	ReachNone
)

func (v Moved) clone() Moved {
	v.From = append([]string(nil), v.From...)
	return v
}

// recordMove links p, whose "Moved" resolve is being decided, with the
// incident that took its failures over.
func (m *Manager) recordMove(p *Incident) {
	if p.SupersededBy == "" {
		return
	}
	p.Moved.Into = p.SupersededBy
	target := m.incidents[p.SupersededBy]
	if target == nil {
		return
	}
	if reachOf(p) == ReachChat {
		// Only a thread in the chat needs telling where the other
		// incident is; a digest line closes in the digest.
		p.Moved.IntoReach = reachOf(target)
	}
	target.Moved.From = appendMovedFrom(target.Moved.From, p.ID)
}

// reachOf is where people find target. Its tier says it, unless a
// message of its own already reached the chat: a thread that fell to
// the digest (Demoted) or a listing that carried its announcement
// (RolledUp) is still there to point at.
func reachOf(target *Incident) MovedReach {
	switch {
	case target.Tier >= Notify || target.Delivery.Demoted() ||
		target.Delivery.RolledUp():
		return ReachChat
	case target.Tier == Digest:
		return ReachSummary
	}
	return ReachNone
}

// appendMovedFrom adds id once, keeping the latest maxMovedFrom.
func appendMovedFrom(from []string, id string) []string {
	for _, have := range from {
		if have == id {
			return from
		}
	}
	from = append(from, id)
	if n := len(from); n > maxMovedFrom {
		from = append([]string(nil), from[n-maxMovedFrom:]...)
	}
	return from
}

package scenarios

import (
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/replay"
)

// eventTTL is how long the API server keeps an Event (the default
// --event-ttl): older Warning events are not listed after a restart.
const eventTTL = time.Hour

// restoreRelist is what kwatch's sources deliver when it starts again at
// at, after the entries before it: the initial list of every object that
// still exists, with its latest attributes and relations, and the
// events the API still holds. Like an informer's initial list it
// records no change; the change history comes back from the state file.
// Every source re-reports its latest state at once, which is what the
// readers of logs, probes and metrics do on their first round.
//
// An object removed (Gone) is not listed, nor are its own relations.
// Relations to it from objects that remain are listed as they were: the
// model keeps an edge to a removed object (only the removed object's own
// relations go with it), and an informer lists the remaining object's
// spec, which still names it (a Deployment's missing PriorityClass).
func restoreRelist(entries []replay.Entry, at time.Time) []replay.Entry {
	s := newRelistState()
	for i, entry := range entries {
		s.fold(i, entry.Observation)
	}
	picked := s.picked(entries, at)
	out := make([]replay.Entry, 0, len(picked))
	for _, i := range picked {
		obs := entries[i].Observation
		obs.At = at
		out = append(out, replay.Entry{At: at, Observation: obs})
	}
	return out
}

// relistKey names one piece of state a later observation replaces: an
// entity's attributes from one source, one relation type, or one note.
// A note is keyed by its message too: events of one reason with
// different messages are different events in the API.
type relistKey struct {
	kind     inventory.ObservationKind
	entity   inventory.EntityID
	source   string
	relation inventory.RelationType
	note     [4]string
}

// relistState folds a log into the latest observation of each key.
type relistState struct {
	latest map[relistKey]int
	// gone is the index of each entity's last removal.
	gone map[inventory.EntityID]int
}

func newRelistState() *relistState {
	return &relistState{
		latest: map[relistKey]int{},
		gone:   map[inventory.EntityID]int{},
	}
}

func (s *relistState) fold(i int, obs inventory.Observation) {
	key := relistKey{kind: obs.Kind, entity: obs.Entity, source: obs.Source}
	switch obs.Kind {
	case inventory.Observed:
	case inventory.Related:
		key.relation = obs.Relation
	case inventory.Noted:
		key.note = [4]string{obs.Note.Source, obs.Note.Reason,
			obs.Note.Topic, obs.Note.Message}
	case inventory.Gone:
		s.gone[obs.Entity] = i
		return
	default:
		return
	}
	s.latest[key] = i
}

// picked are the indices of the observations to deliver again, in log
// order: each key's latest, unless its entity was removed after it or
// it is an event the API no longer holds.
func (s *relistState) picked(entries []replay.Entry, at time.Time) []int {
	var out []int
	for key, i := range s.latest {
		if s.removedAfter(key.entity, i) {
			continue
		}
		note := entries[i].Observation.Note
		if key.kind == inventory.Noted && !note.At.IsZero() &&
			at.Sub(note.At) > eventTTL {
			continue
		}
		out = append(out, i)
	}
	sort.Ints(out)
	return out
}

func (s *relistState) removedAfter(id inventory.EntityID, i int) bool {
	gone, ok := s.gone[id]
	return ok && gone > i
}

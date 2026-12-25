package kube

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// StoreClass is one way a database, cache or queue turns work away.
type StoreClass string

// The classes; each has the words a caller gets in failtext.
const (
	StoreReadOnly      StoreClass = "read-only"
	StoreFull          StoreClass = "connections-full"
	StoreNoMemory      StoreClass = "memory-full"
	StoreCannotSave    StoreClass = "cannot-save"
	StoreReplicaCut    StoreClass = "replica-cut"
	StoreBlocksPublish StoreClass = "publishers-blocked"
	StoreFewReplicas   StoreClass = "replicas-short"
	StoreNoLeader      StoreClass = "no-leader"
)

const (
	storeSource = "store"
	storeReason = "StoreState"
)

// StoreState is a state a store reports about itself in its own numbers.
type StoreState struct {
	Class StoreClass
	// Says is the state in words, after the store's name: "takes no
	// writes: read_only is on". Empty when the state ended.
	Says string
	// Clear is the last reading without the state; zero when it was
	// there from the first one.
	Clear time.Time
}

// StoreStateNote records a state of the store a pod runs, like metric
// evidence: a recorded log replays it.
func StoreStateNote(
	pod inventory.EntityID, state StoreState, at time.Time,
) inventory.Observation {
	clear := "-"
	if !state.Clear.IsZero() {
		clear = state.Clear.UTC().Format(time.RFC3339)
	}
	return inventory.Observation{
		Kind: inventory.Noted, Source: storeSource, At: at, Entity: pod,
		Note: inventory.Note{At: at, FirstSeen: at, Source: storeSource,
			Reason: storeReason, Topic: string(state.Class), Count: 1,
			Message: strings.TrimSpace(clear + " " + state.Says)}}
}

// StoreStates reads the states that stand among notes.
func StoreStates(notes []inventory.Note) []StoreState {
	var out []StoreState
	for _, n := range notes {
		if n.Source != storeSource || n.Reason != storeReason {
			continue
		}
		clear, says, _ := strings.Cut(n.Message, " ")
		if says == "" {
			continue
		}
		state := StoreState{Class: StoreClass(n.Topic), Says: says}
		if at, err := time.Parse(time.RFC3339, clear); err == nil {
			state.Clear = at
		} else if clear != "-" {
			continue
		}
		out = append(out, state)
	}
	return out
}

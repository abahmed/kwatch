package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// Level words a confidence for readers.
type Level = rootcause.Level

// Confidence levels, from ConfidenceFloor up.
const (
	LevelHigh     = rootcause.LevelHigh
	LevelLikely   = rootcause.LevelLikely
	LevelPossible = rootcause.LevelPossible
)

// levelOf words a confidence at or above the floor.
func levelOf(confidence float64) Level {
	return rootcause.LevelOf(confidence)
}

// Explanation is the result of one solve.
type Explanation struct {
	// Areas are the connected groups of failures, in order of their
	// first failure's key.
	Areas []Area
	// Revisit is the earliest time a rule that waits decides
	// differently though nothing in the cluster moves (a pull that has
	// not said why for PullReasonWait). Zero when none waits.
	Revisit time.Time
}

// Area is one connected group of failing entities and its causes.
type Area struct {
	// Failures are the failing entities of the area, sorted.
	Failures []inventory.EntityID
	// Causes are the chosen causes that cover the failures, best
	// first. Empty means the cause is unknown.
	Causes []Cause
	// Unexplained are failures no stated cause covers.
	Unexplained []inventory.EntityID
	// Held are the causes capped for a kind kwatch cannot read that
	// would have covered failures no stated cause covers, then the
	// helper containers held because nothing says why they fail
	// (unclearHelper). They state no cause: they only keep the failures
	// they covered together, as a stated cause would, best first.
	Held []Cause
	// Alternatives are other causes above the floor, best first.
	Alternatives []Cause
	// Unverified names, in plain words, what kwatch could not see where
	// a cause might have been ("secrets in service-c"), sorted.
	Unverified []string
	// Inputs are every entity the solve walked through from the
	// failures, sorted. A change to one of them can change the area.
	Inputs []inventory.EntityID
	// Trace is the reasoning behind the choice.
	Trace Trace
	// ChangeRefuted are the failures that changed just before they
	// began but whose own change a check proves did not break them
	// (refutedChange), sorted. A cause that blamed that change no
	// longer holds.
	ChangeRefuted []inventory.EntityID `json:",omitempty"`
}

// Unknown reports whether no cause reached the confidence floor.
func (a Area) Unknown() bool { return len(a.Causes) == 0 }

// Cause is one explanation of some failures.
type Cause struct {
	// Root is the entity blamed.
	Root inventory.EntityID
	// Row names the propagation row that links the root to its
	// failures ("self" when a workload is its own cause).
	Row string
	// Mode is the root's mode that matched the row.
	Mode detection.Mode
	// Covers lists the failures the cause explains, sorted.
	Covers []inventory.EntityID
	// Chain is one path from the root to a failure it explains.
	Chain []inventory.EntityID
	// Summary states the cause in one sentence.
	Summary string
	// Confidence is between 0 and 1.
	Confidence float64
	// Raw is the score before it was clamped to 1. Causes whose
	// Confidence is capped alike still differ in Raw.
	Raw   float64
	Level Level
	// Contributions lists each scorer's contribution, strongest first.
	Contributions []Contribution
	// Changes are the root's changes inside the causal window.
	Changes []inventory.Change
	// Began is when the root went wrong: its earliest unhealthy finding
	// or change, or for a zone or pool its first broken node. Zero when
	// unknown.
	Began time.Time
	// Onset is when the earliest failure the cause explains began.
	// Zero when unknown.
	Onset time.Time
	// Hops is the failure chain the cause was extended along, from the
	// cause to the deepest failure it explains; empty when it explains
	// only what it reaches directly. See chain.go.
	Hops []Hop `json:",omitempty"`
	// Beyond are the failures one step past ChainMaxHops: they follow
	// from the chain but are not claimed by it.
	Beyond []Hop `json:",omitempty"`
}

// Trace records how an area was solved.
type Trace struct {
	// Candidates are every candidate that was scored, best first.
	Candidates []Cause
	// Rejected are the entities that were considered and dropped.
	Rejected []Rejection
	// Checked lists, per failure, the entities upstream of it that were
	// reached and showed no finding and no change: its node, its image,
	// the configuration it uses. They were checked and found fine, which
	// a message says when no cause is found.
	Checked map[inventory.EntityID][]inventory.EntityID `json:",omitempty"`
	// Compared lists, per failure, the healthy twins the counterfactual
	// checks compared it with: the same image in another workload, the
	// other replicas, the other pods on its node. Each rules a cause in
	// or out; Text says it in words for "what was checked".
	Compared map[inventory.EntityID][]Comparison `json:",omitempty"`
	// Chain is the failure chain of the first chosen cause that has
	// one: what failed after what, and how each step led to the next.
	Chain []Hop `json:",omitempty"`
}

// Comparison is one counterfactual check: what a failure was compared
// with and what that showed.
type Comparison struct {
	// Code is the proof the check gives its cause.
	Code rootcause.ProofCode
	// With is the healthy twin: a workload, a node or a pod.
	With inventory.EntityID
	// Subject is the workload the check is about, for a check of its
	// replicas; zero for any other. Several workloads can fail alike in
	// one incident, and their checks read the same without it.
	Subject inventory.EntityID `json:",omitempty"`
	// Count is the number the code counts, such as the other healthy
	// pods on a node.
	Count int `json:",omitempty"`
	Text  string
}

// Rejection names an entity that was not chosen and why. Insufficient
// marks one dropped only because too few failures share it: a single
// webhook behind an empty Service is its own root, and that is not
// doubt about its cause.
type Rejection struct {
	Root         inventory.EntityID
	Reason       string
	Insufficient bool `json:",omitempty"`
	// Vetoed marks one a check ruled out: the evidence speaks against
	// it, not only the lack of it.
	Vetoed bool `json:",omitempty"`
}

// CauseOf returns the stated cause that covers a failure, and whether
// there is one.
func (e Explanation) CauseOf(id inventory.EntityID) (Cause, bool) {
	for _, area := range e.Areas {
		for _, cause := range area.Causes {
			if containsID(cause.Covers, id) {
				return cause, true
			}
		}
	}
	return Cause{}, false
}

func containsID(ids []inventory.EntityID, id inventory.EntityID) bool {
	for _, candidate := range ids {
		if candidate == id {
			return true
		}
	}
	return false
}

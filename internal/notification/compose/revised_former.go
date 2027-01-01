package compose

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// formerRootSentences say what became of the cause a revision replaced,
// when it recovered: a page for a node that goes on to say the failures
// are the workload's own, while the node is back, would leave the thread
// believing the node is still down. The incident keeps its tier, so the
// update has to say it.
func formerRootSentences(f caseFacts) []sentence {
	former := f.p.FormerRoot()
	if !f.p.Pending.CauseReplaced() || former == (inventory.EntityID{}) {
		return nil
	}
	for _, s := range failing(f.members) {
		if s.Entity == former {
			return nil
		}
	}
	for _, e := range newEvents(f.p) {
		if e.Entity != nil && *e.Entity == former &&
			strings.HasPrefix(e.Text, incident.RecoveredPrefix) {
			return recoveredSentences(f, []inventory.EntityID{former})
		}
	}
	return nil
}

// explainsTold reports a revision whose lead may be told as the cause of
// what the thread heard: a member that failed when the last message went
// out still fails, and is not just the root's own failure, told before in
// the same words, with no cause found for it. Without a record of what
// was told, it may.
func explainsTold(f caseFacts) bool {
	told := toldFailures(f.p)
	if len(told) == 0 {
		return true
	}
	for _, s := range failing(f.members) {
		if _, ok := told[s.Entity]; !ok {
			continue
		}
		if s.Entity != f.p.Root || f.p.Cause != nil ||
			!told.toldAs(s.Entity, s.Summary) {
			return true
		}
	}
	return false
}

// toldRecoveredLead tells the cause found as a new problem: it explains
// nothing the thread was told. What the thread was told failing and that
// recovered follows the lead. The lead's own subject is not said to
// recover, since the lead tells what of it still fails; formerRootSentences
// speak of the former root.
func toldRecoveredLead(f caseFacts, lead []sentence) []sentence {
	failingNow := map[inventory.EntityID]bool{f.p.FormerRoot(): true}
	for _, s := range failing(f.members) {
		failingNow[s.Entity] = true
	}
	var gone []inventory.EntityID
	for id := range toldFailures(f.p) {
		if !failingNow[id] {
			gone = append(gone, id)
		}
	}
	slices.SortFunc(gone, func(a, b inventory.EntityID) int {
		return strings.Compare(a.String(), b.String())
	})
	home := leadSubject(f)
	workloads := slices.DeleteFunc(workloadsOf(f, gone),
		func(id inventory.EntityID) bool { return id == home })
	return append(lead, recoveredSentences(f, workloads)...)
}

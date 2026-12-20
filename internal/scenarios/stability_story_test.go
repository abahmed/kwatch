package scenarios

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/scorecard"
)

// A story is what one replay told people about its causes, message by
// message, so the stability metrics can see a cause that changed or was
// wrong for a while. The accuracy gate sees only each incident's final
// state.

// buildStory lists every message that stated a cause, with whether the
// label allows it. A cause that rootcause.Confirmed does not let a
// message name is not told: the message says it could not confirm one.
// Messages about the label's unrelated incidents are left out.
func buildStory(
	e expectation, log replay.Log, result replay.Result,
) scorecard.Story {
	story := scorecard.Story{
		Name:  e.Name,
		Timed: !e.Quiet && e.Root != rootUnknown && e.SyncAfter == 0,
	}
	if e.Quiet {
		return story
	}
	owners := ownershipOf(log)
	final := finalIncidents(result)
	for _, a := range announcements(result) {
		if slices.Contains(e.Unrelated, a.root()) ||
			!rootcause.Confirmed(a.cause()) {
			continue
		}
		told := toldCause(e, owners, a)
		told.Incident = successor(final, final[a.incident.ID]).ID
		told.Since = firstObservation(log, a.incident,
			failureStart(log, a.incident, a.at))
		story.Told = append(story.Told, told)
	}
	return story
}

// finalIncidents is each incident in its last known state: tracked at
// the end of the replay, or else as last decided.
func finalIncidents(result replay.Result) map[string]incident.Incident {
	final := map[string]incident.Incident{}
	for _, p := range result.Incidents {
		final[p.ID] = p
	}
	for _, d := range result.Decisions {
		final[d.Incident.ID] = latest(final[d.Incident.ID], d.Incident)
	}
	for _, c := range result.Carried {
		final[c.Decision.Incident.ID] = latest(
			final[c.Decision.Incident.ID], c.Decision.Incident)
	}
	return final
}

// toldCause judges one message's stated cause against the label. It is
// wrong when it names a must-not-blame entity, or a root the label does
// not allow (a hedge on an ambiguous label is tolerated, as in
// wrongRoots). It is right when no entity it names is wrong and its
// cause is one of the label's roots or an entity owned by one.
func toldCause(
	e expectation, owners ownership, a announcement,
) scorecard.Told {
	cause := a.cause()
	told := scorecard.Told{At: a.at, Cause: cause.Root.String()}
	stated := []string{a.root(), cause.Root.String()}
	if cause.Rival != nil {
		stated = append(stated, cause.Rival.Root.String())
	}
	told.Wrong = len(wrongRoots(e, allowedRoots(e), owners, a)) > 0 ||
		slices.ContainsFunc(stated, func(id string) bool {
			return slices.Contains(e.MustNotBlame, id)
		})
	roots := map[string]bool{}
	for _, root := range e.roots() {
		roots[root] = true
	}
	told.Right = !told.Wrong && owners.allows(told.Cause, roots)
	return told
}

// failingCounts counts the distinct failing findings per entity over a
// whole replay, advisories left out. It is what a rule that knows
// nothing about causes can see.
func failingCounts(result replay.Result) map[string]int {
	seen := map[detection.Key]bool{}
	note := func(p incident.Incident) {
		for key, finding := range p.Members {
			if !finding.Advisory {
				seen[key] = true
			}
		}
	}
	for _, p := range result.Incidents {
		note(p)
	}
	for _, d := range result.Decisions {
		note(d.Incident)
	}
	for _, c := range result.Carried {
		note(c.Decision.Incident)
	}
	counts := map[string]int{}
	for key := range seen {
		counts[key.Entity.String()]++
	}
	return counts
}

// scoreBaseline adds one scenario to the trivial baseline: the entity
// with the most failing findings is blamed, and it is right when it is
// the label's root or owned by it. The engine's first root, as the
// accuracy gate scored it, is counted next to it.
func scoreBaseline(
	b *scorecard.Baseline, v verdict, log replay.Log, result replay.Result,
) {
	if v.expect.Quiet || len(v.cases) == 0 {
		return
	}
	guess := scorecard.NaiveBlame(failingCounts(result))
	right := guess != "" && ownershipOf(log).allows(guess,
		map[string]bool{v.expect.Root: true})
	b.Scenarios++
	if right {
		b.Right++
	}
	if v.expect.Root != rootUnknown {
		b.WithRoot++
		if right {
			b.RightWithRoot++
		}
	}
	if v.cases[0].Correct {
		b.EngineRight++
		if v.cases[0].Stated() {
			b.EngineStated++
		}
	}
}

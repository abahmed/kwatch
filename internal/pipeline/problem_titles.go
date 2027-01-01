package pipeline

import (
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// titleProblems writes the problem title of every incident whose
// problem opened or changed in this solve (see incident/problem.go):
// the lead of its announcement, before any message is sent. An
// incident that settles before alerting, and one only a digest lists,
// is then named by what fails rather than by its root's key. A writer
// that panics on one incident costs that title only.
func (a *announcer) titleProblems(now time.Time) {
	for _, p := range a.incidents.TakeUntitled() {
		contain("compose", "problem title", func() {
			short, full := a.problemTitle(p, now)
			a.incidents.SetProblemAbout(p.ID, short, full,
				a.messages.ProblemSubject(p, a.kindNames(p), now))
		})
		if p.StepsStale() {
			contain("compose", "steps", func() {
				a.incidents.SetSteps(p.ID, a.problemSteps(p, now))
			})
		}
	}
}

// problemSteps are the steps the composer writes for p's diagnosis as
// it stands: a revised cause brings its own steps to the dashboard
// before, or without, a message about it.
func (a *announcer) problemSteps(
	p incident.Incident, now time.Time,
) []incident.FixStep {
	d := incident.Decision{Incident: p, Action: incident.Update}
	// Steps carry no dashboard link, and asking for its address can wait
	// for the first list of the routes, which only this loop applies.
	w := a.messages
	w.Dashboard = nil
	return FixSteps(w.Write(d, now), p)
}

// problemTitle is the composer's problem title of p, bounded and uncut.
func (a *announcer) problemTitle(
	p incident.Incident, now time.Time,
) (string, string) {
	return a.messages.ProblemTitles(p, a.kindNames(p), now)
}

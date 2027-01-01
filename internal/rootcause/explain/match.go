package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// state is what one side of a row is matched against: an entity, the
// modes it shows and their health.
type state struct {
	id    inventory.EntityID
	modes []modeHealth
	// text is the effect's error text, for signals.
	text string
	// errText is the quoted error text alone, without kwatch's own
	// finding summaries, for signals that need the exact wording; empty
	// for a pod set up since its last node-agent error (setupOver).
	errText string
	// verdicts are modes of the entity's containers that settle how
	// the entity itself fails; a side with Unless refuses them.
	verdicts []detection.Mode
	// ran marks an effect whose container has started (hasRun), and
	// agent one a DaemonSet runs on every node (daemonPod).
	ran, agent bool
	// newRevision marks an effect whose pod runs the newest revision
	// while the previous one serves (onNewRevision).
	newRevision bool
}

// modeHealth is one mode an entity shows with the health it implies.
type modeHealth struct {
	mode   detection.Mode
	health detection.Health
	// pseudo marks a mode that is not a finding (a change, an
	// absence). A side matches it only when it names it.
	pseudo bool
}

// anyModeMatches reports whether mode is one of wants or a finer mode
// below one of them.
func anyModeMatches(wants []detection.Mode, mode detection.Mode) bool {
	for _, want := range wants {
		if mode.Within(want) {
			return true
		}
	}
	return false
}

// kindMatches reports whether the side selects the entity's kind. Pod
// sides also select containers, which fail on behalf of their pod.
func (s Side) kindMatches(id inventory.EntityID) bool {
	if s.Group != AnyGroup && s.Group != id.Group {
		return false
	}
	if s.Custom && id.Group == "" {
		return false
	}
	if s.Kind == AnyKind || s.Kind == id.Kind {
		return true
	}
	return s.Kind == kube.KindPod && id.Kind == kube.KindContainer
}

// refusedBy reports a verdict the side's Unless excludes.
func (s Side) refusedBy(verdicts []detection.Mode) bool {
	for _, verdict := range verdicts {
		if anyModeMatches(s.Unless, verdict) {
			return true
		}
	}
	return false
}

// healthMatches reports whether health is one the side accepts.
func (s Side) healthMatches(health detection.Health) bool {
	if len(s.Health) == 0 {
		return health == detection.Failing || health == detection.Degraded
	}
	for _, want := range s.Health {
		if want == health {
			return true
		}
	}
	return false
}

// matches reports whether the side selects the state, and the first
// mode that made it match.
func (s Side) matches(st state) (modeHealth, bool) {
	return s.matchesBut(st, nil)
}

// matchesBut is matches over the modes not in excluded: the effect
// modes a cause cannot produce (contradicted).
func (s Side) matchesBut(
	st state, excluded []detection.Mode,
) (modeHealth, bool) {
	text := st.text
	if s.Signal == SignalNodeAgent {
		text = st.errText
	}
	if !s.kindMatches(st.id) || !hasSignal(s.Signal, text) ||
		s.refusedBy(st.verdicts) || s.NewRevision && !st.newRevision ||
		s.NotNewRevision && st.newRevision {
		return modeHealth{}, false
	}
	for _, mh := range st.modes {
		if !anyModeMatches(excluded, mh.mode) && s.acceptsMode(mh) {
			return mh, true
		}
	}
	return modeHealth{}, false
}

// acceptsMode reports whether the side matches an entity in mode mh,
// leaving its kind, signal and verdicts aside.
func (s Side) acceptsMode(mh modeHealth) bool {
	if !s.healthMatches(mh.health) || anyModeMatches(s.NotModes, mh.mode) {
		return false
	}
	return (len(s.Modes) == 0 && !mh.pseudo) ||
		anyModeMatches(s.Modes, mh.mode)
}

// rowMatch is the row that links one cause to one effect.
type rowMatch struct {
	row        Row
	causeMode  detection.Mode
	effectMode detection.Mode
	// inferred marks a cause that matched on a pseudo mode: a change,
	// an absence, or a state read from the effect's own text.
	inferred bool
	// alone is the best match one workload is enough for, kept when this
	// one needs several: it stands when too few workloads fail.
	alone *rowMatch
}

// minWorkloads is the fewest distinct workloads the match needs.
func (m rowMatch) minWorkloads() int {
	if m.inferred && m.row.InferredMinWorkloads > m.row.MinWorkloads {
		return m.row.InferredMinWorkloads
	}
	return m.row.MinWorkloads
}

// bestRow returns the matching row with the highest prior, and with it
// the best one a single workload is enough for (rowMatch.alone).
func bestRow(
	table []Row, cause state, link LinkType, effect state,
) (rowMatch, bool) {
	best, ok := bestRowOf(table, cause, link, effect, false)
	// A need raised only because the match is inferred is about the
	// proof, which a weaker row does not have either.
	if !ok || best.row.MinWorkloads <= 1 {
		return best, ok
	}
	if alone, ok := bestRowOf(table, cause, link, effect, true); ok {
		best.alone = &alone
	}
	return best, true
}

// bestRowOf is the matching row with the highest prior, of those one
// workload is enough for when alone. Rows are scanned in table order,
// so on equal priors the first row wins.
func bestRowOf(
	table []Row, cause state, link LinkType, effect state, alone bool,
) (rowMatch, bool) {
	var best rowMatch
	found := false
	for _, row := range table {
		if row.Link != link || (found && row.Prior <= best.row.Prior) {
			continue
		}
		causeMode, ok := row.Cause.matches(cause)
		if !ok {
			continue
		}
		effectMode, ok := row.Effect.matchesBut(effect,
			effect.contradicted(causeMode.mode))
		if !ok {
			continue
		}
		match := rowMatch{row: row, causeMode: causeMode.mode,
			effectMode: effectMode.mode, inferred: causeMode.pseudo}
		if alone && match.minWorkloads() > 1 {
			continue
		}
		best, found = match, true
	}
	return best, found
}

// findingModes returns the modes of findings that are not healthy.
func findingModes(findings []detection.Finding) []modeHealth {
	var out []modeHealth
	for _, f := range findings {
		if f.Health == detection.Healthy || f.Advisory || settingOnly(f) {
			continue
		}
		out = append(out, modeHealth{mode: f.Mode, health: f.Health})
	}
	return out
}

// unhealthy reports whether a finding shows the entity failing or
// degraded.
func unhealthy(f detection.Finding) bool {
	// A risk is advice about configuration, not a failure to explain
	// nor a state that explains anything.
	return !f.Advisory && !settingOnly(f) &&
		(f.Health == detection.Failing || f.Health == detection.Degraded)
}

// settingOnly reports a finding read from a setting alone, such as an
// address no Service has. The pod may run well beside it, so it neither
// dates the pod's failure nor makes the pod fail on its own: a database
// that dies later is still the cause. A failure the setting does cause
// shows in the program's own log.
func settingOnly(f detection.Finding) bool {
	return f.Mode.Within(detection.ModeServiceAddress)
}

// RowTakesMode reports whether a row of that name can explain a failure
// in mode: its effect side names the mode, or names none. A name no row
// has reports true, so a cause from outside the table is not doubted.
func RowTakesMode(name string, mode detection.Mode) bool {
	named := false
	for _, row := range propagation {
		if row.Name != name {
			continue
		}
		named = true
		e := row.Effect
		if !anyModeMatches(e.NotModes, mode) &&
			(len(e.Modes) == 0 || anyModeMatches(e.Modes, mode)) {
			return true
		}
	}
	return !named
}

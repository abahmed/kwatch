package scenarios

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// What a scenario shows about a rule or a detector reason, as flags.
// The key of a rule is "rule/<row name>", of a reason "reason/<name>".
const (
	// markWin: it is behind the cause people were told for an expected
	// root.
	markWin uint8 = 1 << iota
	// markLoss: it fired but is not behind a told cause.
	markLoss
	// markStrong: it fired where the label forbids blaming it (the
	// entity is in MustNotBlame, or the scenario must stay quiet).
	markStrong
	// markWeak: it fired on something other than the expected root, so
	// the label's root pins it down without naming it.
	markWeak
)

// seenCause is a candidate or a chosen cause: a row and the entity it
// blames.
type seenCause struct{ rule, root string }

// contest is one chosen cause and a rival candidate that explains some
// of the same failures.
type contest struct{ win, lose seenCause }

// firingRecorder watches every solve of one replay. It is the explainer
// of the engine, so nothing else about the replay changes.
type firingRecorder struct {
	inner *explain.Solver
	mu    sync.Mutex
	// candidates holds every scored candidate with its best raw score.
	candidates map[seenCause]float64
	// covers holds the failures each chosen cause explained, per root.
	covers map[string]map[string]bool
	// findings holds the reasons seen on each entity.
	findings map[string]map[string]bool
	// margins holds the smallest raw lead a chosen cause had over each
	// rival that shared failures with it.
	margins map[contest]float64
}

func newFiringRecorder() *firingRecorder {
	return &firingRecorder{inner: explain.NewSolver(),
		candidates: map[seenCause]float64{},
		covers:     map[string]map[string]bool{},
		findings:   map[string]map[string]bool{},
		margins:    map[contest]float64{}}
}

func (r *firingRecorder) Solve(
	s explain.Snapshot, dirty []inventory.EntityID,
) []explain.Area {
	areas := r.inner.Solve(s, dirty)
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, found := range s.Findings {
		for _, f := range found {
			r.noteReason(id.String(), f.Reason)
		}
	}
	for _, area := range areas {
		r.noteArea(area)
	}
	return areas
}

// Due passes the solver's timer through, so the recorder sees the
// solves a waiting rule makes in production.
func (r *firingRecorder) Due(now time.Time) bool {
	return r.inner.Due(now)
}

func (r *firingRecorder) noteReason(entity, reason string) {
	if r.findings[entity] == nil {
		r.findings[entity] = map[string]bool{}
	}
	r.findings[entity][reason] = true
}

func (r *firingRecorder) noteArea(area explain.Area) {
	for _, c := range area.Trace.Candidates {
		key := seenCause{c.Row, c.Root.String()}
		if raw, ok := r.candidates[key]; !ok || c.Raw > raw {
			r.candidates[key] = c.Raw
		}
	}
	for _, win := range area.Causes {
		r.noteChosen(win)
		for _, c := range area.Trace.Candidates {
			r.noteContest(win, c)
		}
	}
}

func (r *firingRecorder) noteChosen(c explain.Cause) {
	root := c.Root.String()
	if r.covers[root] == nil {
		r.covers[root] = map[string]bool{root: true}
	}
	for _, id := range c.Covers {
		r.covers[root][id.String()] = true
	}
}

func (r *firingRecorder) noteContest(win, c explain.Cause) {
	if c.Root == win.Root || !sharesFailure(win.Covers, c.Covers) {
		return
	}
	key := contest{seenCause{win.Row, win.Root.String()},
		seenCause{c.Row, c.Root.String()}}
	lead := win.Raw - c.Raw
	if old, ok := r.margins[key]; !ok || lead < old {
		r.margins[key] = lead
	}
}

func sharesFailure(a, b []inventory.EntityID) bool {
	return slices.ContainsFunc(a, func(id inventory.EntityID) bool {
		return slices.Contains(b, id)
	})
}

// firing is what one scenario showed about rules and reasons.
type firing struct {
	name   string
	expect expectation
	// passed: the scenario met its label.
	passed bool
	// told is the rule people were told for each expected root, and
	// levels the confidence level it was told at.
	told, levels map[string]string
	// marks holds the flags of each rule and reason key.
	marks map[string]uint8
	// contests are the rivalries behind a told cause.
	contests map[contest]float64
}

// firingOf judges a replay and reads what the recorder saw.
func firingOf(
	e expectation, v verdict, rec *firingRecorder,
) firing {
	f := firing{name: e.Name, expect: e, passed: len(v.problems()) == 0,
		told: map[string]string{}, levels: map[string]string{},
		marks:    map[string]uint8{},
		contests: map[contest]float64{}}
	rules := map[string]string{}
	for _, p := range v.incidents {
		if p.Cause != nil && slices.Contains(e.roots(), p.Root) {
			rules[p.Cause.Root.String()] = p.Cause.Rule
			f.told[p.Root] = p.Cause.Rule
			f.levels[p.Root] = string(rootcause.LevelOf(p.Cause.Score))
		}
	}
	f.markRules(rec, rules)
	f.markReasons(rec, rules)
	for c, lead := range rec.margins {
		if rules[c.win.root] == c.win.rule {
			f.contests[c] = lead
		}
	}
	return f
}

func (f *firing) markRules(rec *firingRecorder, told map[string]string) {
	for c := range rec.candidates {
		if c.rule == "" {
			continue
		}
		key := "rule/" + c.rule
		switch rule, isTold := told[c.root]; {
		case isTold && rule == c.rule:
			f.marks[key] |= markWin
		case isTold:
			f.marks[key] |= markLoss
		default:
			f.marks[key] |= markLoss | f.pinned(c.root)
		}
	}
}

func (f *firing) markReasons(rec *firingRecorder, told map[string]string) {
	explained := map[string]bool{}
	for root := range told {
		for id := range rec.covers[root] {
			explained[id] = true
		}
		explained[root] = true
	}
	for entity, reasons := range rec.findings {
		for reason := range reasons {
			for _, key := range reasonKeys(reason) {
				if explained[entity] {
					f.marks[key] |= markWin
					continue
				}
				f.marks[key] |= markLoss | f.pinned(entity)
			}
		}
	}
}

// reasonKeys are the keys a finding reason counts toward: its own and,
// for a reason built on a prefix ("NodeCondition.MemoryPressure"), the
// prefix entry of the reason tables ("NodeCondition.").
func reasonKeys(reason string) []string {
	keys := []string{"reason/" + reason}
	if i := strings.Index(reason, "."); i >= 0 && i < len(reason)-1 {
		keys = append(keys, "reason/"+reason[:i+1])
	}
	return keys
}

// pinned says how the label holds an entity that was not the cause:
// strongly when it is listed, or the scenario must stay quiet, weakly
// when the label only names another root.
func (f *firing) pinned(entity string) uint8 {
	switch {
	case slices.Contains(f.expect.MustNotBlame, entity) || f.expect.Quiet:
		return markStrong | markWeak
	case allowedRoots(f.expect)[entity]:
		return 0
	case f.expect.Root != "":
		return markWeak
	}
	return 0
}

var (
	firingsOnce sync.Once
	firingsAll  []firing
)

// scenarioFirings replays every labelled scenario from its generator
// with a recorder and returns what each showed, sorted by name. The
// result is computed once per test run.
func scenarioFirings(t *testing.T) []firing {
	t.Helper()
	firingsOnce.Do(func() { firingsAll = replayFirings(t) })
	if firingsAll == nil {
		t.Fatal("the scenario firings were not collected")
	}
	return firingsAll
}

func replayFirings(t *testing.T) []firing {
	t.Helper()
	lib := library()
	out := make([]firing, len(lib))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, s := range lib {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			out[i] = replayFiring(t, s)
		}()
	}
	wg.Wait()
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

func replayFiring(t *testing.T, s scenario) firing {
	log := s.generate(scenarioStart, "")
	opts := s.expect.options(log.Start)
	rec := newFiringRecorder()
	deps := composeWithExplainer(kindSet(s.expect.hiddenKinds()), nil, rec)
	result, err := replay.Run(context.Background(), log,
		withSync(deps, opts), opts)
	if err != nil {
		t.Error(err)
		return firing{name: s.expect.Name}
	}
	return firingOf(s.expect, judge(s.expect, log, result), rec)
}

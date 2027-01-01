package detection

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Context is what a detector may read. A detector whose condition depends
// on elapsed time calls RecheckAfter so the entity is evaluated again when
// the condition can change, instead of waiting for the next event.
type Context struct {
	Model inventory.Reader
	Now   time.Time

	recheck     *time.Duration
	synced      func(inventory.Kind) bool
	fresh       func(inventory.Kind) bool
	unsynced    *[]inventory.Kind
	unsure      *[]string
	misses      *int
	specialised bool
	onsets      *onsetScope
	pass        *passCache
}

// Specialised reports whether a detector registered for the entity's own
// kind (not AnyKind) evaluates it. Fallback detectors leave conditions,
// phase and deletion of such kinds to that detector.
func (c Context) Specialised() bool { return c.specialised }

// Synced reports whether the kind is fully watched. Detectors must not
// conclude that an object is missing when its kind is not synced, for
// example because RBAC denies listing it.
//
// A kind that is not synced is noted in the Evaluation, so the caller can
// evaluate the entity again when the kind syncs: an absent object that
// was never listed raises no event of its own to do it.
//
// Synced makes the whole detector unsure: every finding it raised before
// is kept, and its onsets too. It suits a detector that returns at once
// when the kind is not synced. A detector with findings that do not
// depend on the kind calls SyncedFor, naming the reasons that do.
func (c Context) Synced(kind inventory.Kind) bool {
	if c.synced == nil || c.synced(kind) {
		return true
	}
	c.noteUnsynced(kind)
	if c.misses != nil {
		*c.misses++
	}
	return false
}

// Readable reports whether kind has synced, like Synced, but records
// nothing: for context a finding only adds when it can, whose absence
// must not hold the finding back as unsure.
func (c Context) Readable(kind inventory.Kind) bool {
	return c.synced == nil || c.synced(kind)
}

// Fresh reports whether the watch of kind still gets through. A synced
// kind whose watch keeps failing holds what was true when it broke, so a
// detector that would raise from the passage of time alone (a run that
// did not start) asks first; when it is not fresh the detector is
// Undecided and neither raises nor clears.
func (c Context) Fresh(kind inventory.Kind) bool {
	if c.fresh == nil || c.fresh(kind) {
		return true
	}
	c.Undecided()
	return false
}

// Undecided says the detector cannot judge the entity now: a source it
// reads is stale (a scan that failed, an API server that does not
// answer). Like a kind that is not synced, its earlier findings and onsets
// are kept, neither raised anew nor cleared, until it can judge again.
func (c Context) Undecided() {
	if c.misses != nil {
		*c.misses++
	}
}

// RecheckAfter asks for another evaluation of this entity after delay. The
// earliest request wins.
func (c Context) RecheckAfter(delay time.Duration) {
	if c.recheck == nil || delay <= 0 {
		return
	}
	if *c.recheck == 0 || delay < *c.recheck {
		*c.recheck = delay
	}
}

// Evaluation is the result of evaluating one entity.
type Evaluation struct {
	Findings []Finding
	// RecheckAfter is zero when no time-based condition is pending.
	RecheckAfter time.Duration
	// Unsynced lists the kinds a detector needed that were not synced.
	// The entity must be evaluated again once they are.
	Unsynced []inventory.Kind
	// Panicked names the detectors that panicked while evaluating the
	// entity. What they would have said is unknown, so the caller keeps
	// the findings they raised before (Keeping) and applies the other
	// detectors' fresh results as usual.
	Panicked []string
	// UnsyncedBy names the detectors that needed a kind not synced. Like
	// a panic, that leaves what they would say unknown, so Keeping keeps
	// their earlier findings rather than clearing them.
	UnsyncedBy []string
	// UnsureReasons names the reasons a detector could not judge (see
	// Context.SyncedFor). Keeping keeps the earlier findings of those
	// reasons only; the detector's other findings clear as usual.
	UnsureReasons []string
	// Stale reports that the watch of the entity's kind no longer gets
	// through (see stale.go): what is new here came from the passage of
	// time alone.
	Stale bool
}

// Detector evaluates entities of the kinds it declares.
type Detector interface {
	// Name is a stable identifier used in diagnostics.
	Name() string
	// Kinds lists the entity kinds this detector evaluates.
	Kinds() []inventory.Kind
	// Detect returns the findings that currently hold for entity.
	Detect(ctx Context, entity inventory.Entity) []Finding
}

// Fallback marks a detector whose findings only fill gaps: it runs after
// every other detector of the entity, and the registry drops a fallback
// finding whose Mode a non-fallback finding of the same entity already
// reports, so an entity is never announced twice for one failure. A
// fallback condition finding (Mode prefixed ConditionMode) also yields to
// any non-fallback finding of the entity: the specialised detector has
// read the same status and named it better.
type Fallback interface {
	Detector
	// Fallback is a marker; it does nothing.
	Fallback()
}

// AnyKind registers a detector for every entity kind, such as one that
// reads Warning events attached to any object.
const AnyKind inventory.Kind = "*"

// Registry groups detectors by kind. It is built once at composition time;
// afterwards only its onset memory changes, as entities are evaluated.
type Registry struct {
	byKind map[inventory.Kind][]Detector
	synced func(inventory.Kind) bool
	fresh  func(inventory.Kind) bool
	onsets *onsets
	pass   passCache
}

// NewRegistry indexes detectors by kind. synced reports which kinds are
// fully watched; nil treats every kind as synced.
func NewRegistry(
	synced func(inventory.Kind) bool, detectors ...Detector,
) *Registry {
	r := &Registry{
		byKind: make(map[inventory.Kind][]Detector), synced: synced,
		onsets: newOnsets(),
	}
	for _, detector := range detectors {
		for _, kind := range detector.Kinds() {
			r.byKind[kind] = append(r.byKind[kind], detector)
		}
	}
	return r
}

// SetFresh sets what Context.Fresh reads: whether a synced kind's watch
// still gets through. It is set once at composition, before the first
// Evaluate; nil, the default, treats every kind as fresh.
func (r *Registry) SetFresh(fresh func(inventory.Kind) bool) {
	r.fresh = fresh
}

// Watching reports whether a detector remembers an ongoing bad state of
// id: it asked for the state's onset at the last evaluation, so the
// state is waited out or already raised. Tracked values do not count.
func (r *Registry) Watching(id inventory.EntityID) bool {
	return r.onsets.watching(id)
}

// Evaluate runs every detector for the entity's kind. An absent entity is
// evaluated only by AnyKind detectors, which read notes (events) that can
// concern objects kwatch does not model.
func (r *Registry) Evaluate(
	model inventory.Reader, now time.Time, id inventory.EntityID,
) Evaluation {
	entity, present := model.Entity(id)
	if !present {
		entity = inventory.Entity{ID: id}
	}
	var recheck time.Duration
	var unsynced []inventory.Kind
	var unsureReasons []string
	var misses int
	scope := r.onsets.begin(id, entity.FirstSeen)
	var unsure []string
	done := false
	defer func() { r.onsets.finish(id, scope, unsure, done) }()
	ctx := Context{
		Model: model, Now: now, recheck: &recheck, synced: r.synced,
		fresh: r.fresh, unsynced: &unsynced, misses: &misses,
		unsure:      &unsureReasons,
		specialised: present && len(r.byKind[id.Kind]) > 0,
		onsets:      scope,
		pass:        &r.pass,
	}
	groups := [][]Detector{r.byKind[AnyKind]}
	if present {
		groups = append(groups, r.byKind[id.Kind])
	}
	out, fallback, run := runDetectors(ctx, groups, entity)
	panicked := run.panicked
	// A detector that panicked, or returned early for an unsynced kind
	// or a stale source, could not ask for its onsets: they are kept.
	unsure = append(slices.Clone(panicked), run.unsynced...)
	done = true
	out = append(out, withoutReportedModes(fallback, out)...)
	keepStarts(ctx, out)
	if len(panicked) > 0 {
		ctx.RecheckAfter(incompleteRecheck)
	}
	stale := present && r.staleOver(ctx, id)
	return Evaluation{Stale: stale, Findings: collapseReasons(out),
		RecheckAfter: recheck,
		Unsynced:     unsynced, Panicked: panicked, UnsyncedBy: run.unsynced,
		UnsureReasons: unsureReasons}
}

// runDetectors runs the detector groups in order and returns the findings
// of the regular and of the fallback detectors, and the names of the
// detectors that panicked.
// unsure names the detectors whose result says nothing about their
// earlier findings: they panicked, or needed a kind not synced.
type unsure struct{ panicked, unsynced []string }

func runDetectors(
	ctx Context, groups [][]Detector, entity inventory.Entity,
) (out, fallback []Finding, run unsure) {
	for _, group := range groups {
		for _, detector := range group {
			ctx.onsets.running(detector.Name())
			missed := ctx.missCount()
			found, ok, waits := detectWaiting(ctx, detector, entity)
			ctx.onsets.settle(detector.Name(), found, waits)
			if !ok {
				run.panicked = append(run.panicked, detector.Name())
			}
			if ctx.missCount() > missed {
				run.unsynced = append(run.unsynced, detector.Name())
			}
			if _, ok := detector.(Fallback); ok {
				fallback = append(fallback, found...)
			} else {
				out = append(out, found...)
			}
		}
	}
	return out, fallback, run
}

// detectWaiting is detectContained that also reports whether the
// detector asked for a later look (RecheckAfter).
func detectWaiting(
	ctx Context, detector Detector, entity inventory.Entity,
) ([]Finding, bool, bool) {
	var asked time.Duration
	all := ctx.recheck
	ctx.recheck = &asked
	found, ok := detectContained(ctx, detector, entity)
	if all != nil && asked > 0 && (*all == 0 || asked < *all) {
		*all = asked
	}
	return found, ok, asked > 0
}

func (c Context) missCount() int {
	if c.misses == nil {
		return 0
	}
	return *c.misses
}

// collapseReasons keeps one finding per reason of an entity, the most
// serious (the first on a tie), at the position of the first. The
// tracker keys findings by entity and reason, so a duplicate would
// silently overwrite or flap against its twin.
func collapseReasons(found []Finding) []Finding {
	index := make(map[string]int, len(found))
	out := found[:0]
	for _, f := range found {
		i, seen := index[f.Reason]
		if !seen {
			index[f.Reason] = len(out)
			out = append(out, f)
		} else if f.Severity > out[i].Severity {
			out[i] = f
		}
	}
	return out
}

// detect runs one detector and completes its findings.
func detect(
	ctx Context, detector Detector, entity inventory.Entity,
) []Finding {
	found := detector.Detect(ctx, entity)
	for i, s := range found {
		s = Classify(s)
		s.Entity = entity.ID
		s = withPlace(entity, s)
		s.Detector = detector.Name()
		if s.Since.IsZero() {
			s.Since = ctx.Now
		}
		found[i] = s
	}
	return found
}

// withoutReportedModes drops the fallback findings whose Mode one of the
// specialised findings already reports, and fallback condition findings
// when any specialised finding exists.
func withoutReportedModes(fallback, specialised []Finding) []Finding {
	if len(fallback) == 0 || len(specialised) == 0 {
		return fallback
	}
	reported := make(map[Mode]bool, len(specialised))
	for _, f := range specialised {
		reported[f.Mode] = true
	}
	kept := fallback[:0]
	for _, f := range fallback {
		if reported[f.Mode] || strings.HasPrefix(string(f.Mode), ConditionMode) {
			continue
		}
		kept = append(kept, f)
	}
	return kept
}

package incident

import (
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// Explainer solves the areas of failures a change can affect and
// returns the areas it solved again. *explain.Solver is the production
// explainer; it caches areas, so it must see every Apply.
type Explainer interface {
	Solve(s explain.Snapshot, dirty []inventory.EntityID) []explain.Area
}

// waiter is an Explainer whose answer can change with time alone.
type waiter interface {
	Due(now time.Time) bool
}

// SolveDue reports whether the explainer waits for a time that has come,
// so an Apply at now explains something again though nothing moved.
func (m *Manager) SolveDue(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.explainer.(waiter)
	return ok && w.Due(now)
}

// Manager owns every incident. It is safe for concurrent use.
type Manager struct {
	mu        sync.Mutex
	cfg       Config
	override  overrides
	explainer Explainer
	incidents map[string]*Incident
	byMember  map[detection.Key]string
	// byRoot maps a root to the ID of its latest incident. The ID is not
	// derived from the root: a revised cause changes the root and keeps
	// the ID.
	byRoot map[string]string
	// former maps a root an incident was moved away from to that
	// incident's ID, for retakeFormer. Restore rebuilds it from the
	// FormerRoot of each record.
	former map[string]string
	// pastRoots maps every root an incident left to its ID, for a
	// failure that returns there after it resolved (past_roots.go).
	pastRoots map[string]string
	// groups maps a node, zone or pool root that joined a node outage
	// to the ID of the incident it joined (see node_group.go).
	groups map[string]string
	// left remembers the findings that left an announced node incident,
	// for retakeSuspect.
	left map[detection.Key]leftNode
	// flips remembers the root each finding last left, for damping a
	// cause that swings back (see attach_damp.go).
	flips map[detection.Key]flip
	// reworded remembers, per pod, the incident of another root a
	// failure of it left while the pod still failed (attach_reworded.go).
	reworded map[inventory.EntityID]toldPod
	// untitled are the incidents whose problem title is due (see
	// problem.go).
	untitled map[string]bool
	// formerOf maps a member key restored incidents were saved with to
	// their IDs, until it is placed again (restored_moved.go).
	formerOf map[detection.Key][]string
	// rejoin holds what restored incidents were saved with, for the
	// failures that go back to them (restore_rejoin.go).
	rejoin rejoin
	// seq numbers new incident IDs; nonce tells IDs of one store
	// apart from those of an earlier, reset store (see newID).
	seq   int
	nonce string
	// restoreGrace bounds how long recovery of restored incidents waits
	// for detectors to re-raise their findings; graceSettled is when
	// the model was rebuilt, from which each one may leave the grace
	// sooner (grace_rebuilt.go).
	restoreGrace time.Time
	graceSettled time.Time
	// graceLeft is, per restored incident whose members all left
	// inside the grace, when they did (grace_left.go).
	graceLeft map[string]time.Time
	// startsSaved is when the detection clocks this run restored were
	// saved (restored_return.go); zero without them.
	startsSaved time.Time
	// lookedFrom is when the run whose clocks this one restored first
	// looked (ContinueFrom); zero without one.
	lookedFrom time.Time
	// started is when the manager first ran (own_start.go), latest
	// the time of the latest Apply or Tick: decisions date their news
	// with it (noteNews).
	started, latest time.Time
	// gaps are the recovering incidents whose workload kept crashing
	// while they recovered (crash_gap.go).
	gaps map[string]bool
	// quietIDs are the incidents that resolved without a decision, until
	// TakeQuietResolves reports them.
	quietIDs []string
	// confirmed are the told incidents whose recovery was confirmed,
	// until TakeConfirmed hands them over.
	confirmed []string
	// events are the closes and reopens made without a decision, until
	// TakeLifecycleEvents reports them (audit_events.go).
	events []LifecycleEvent
	// changed collects the incidents an Apply touched, refreshed once
	// at its end.
	changed map[string]bool
	// toldFails are the answers of toldRootFails in this Apply.
	toldFails map[string]toldFail
	// model is the inventory of the latest Apply. Resolves read its change
	// history to judge how an incident was fixed.
	model inventory.HistoryReader
	// opened lists the IDs of incidents opened since TakeOpened was last
	// called.
	opened []string
	// fresh lists the incidents opened in the current Apply, logged
	// once at its end (see logOpened).
	fresh []freshIncident
	// resolved orders the resolved incidents for expiry and bounds.
	resolved resolvedIndex
	// refingerprint lists restored announced incidents whose stored
	// fingerprint is still to be replaced by the current one (see
	// adoptFingerprints).
	refingerprint []string
	// told holds what restored incidents told (restore_told.go).
	told map[string]toldView
	// churn tracks node churn and the findings held for it.
	churn nodeChurn
	// nodesDirty is set when a node entity changed since churn last
	// looked at the nodes, so a look is only made when it can find
	// something new.
	nodesDirty bool
	// aged holds the old low findings that opened no incident (see
	// old_problem.go), until they clear or change. Nil until the first.
	aged map[detection.Key]detection.Finding
	// rising is the old low finding the attach under way found worse
	// (noteRose); the zero key otherwise.
	rising detection.Key
	// leftovers counts, per absent backend, the objects the findings of
	// the latest Apply say it left behind (leftover.go).
	leftovers map[inventory.EntityID]int
	// removals are the findings of the latest Apply that are not low
	// alone and were marked leftovers of a removed install
	// (leftover_removal.go).
	removals map[detection.Key]bool
	// wave tracks nodes added and removed in numbers, and scaleHolds
	// the settling pages it holds (scale_wave.go).
	wave       scaleWave
	scaleHolds map[string]bool
	// plan is the history of mass scale-downs and scale-ups and what
	// the latest look found (planned_ops.go).
	plan plannedOps
	// scaled are the autoscaler findings joined to their target's
	// incident, with since when the target has ready replicas again
	// (attach_scaled.go).
	scaled map[detection.Key]time.Time
	// heldSince is, per entity whose findings the latest evaluation held
	// over a kind kwatch cannot verify now, since when (unverified.go).
	heldSince map[inventory.EntityID]time.Time
	// scopeWaiting are the incidents whose announcement waits for the
	// scope's verdict (scope_waiting.go).
	scopeWaiting map[string]bool
	// view is the latest published View and revision its number
	// (view.go); revision is guarded by mu.
	view     atomic.Pointer[View]
	revision uint64
}

// NewManager builds a manager that explains failures with explainer.
// A nil explainer takes a fresh explain.Solver.
func NewManager(cfg Config, explainer Explainer) *Manager {
	if explainer == nil {
		explainer = explain.NewSolver()
	}
	nonce := cfg.IDNonce
	if nonce == "" {
		nonce = randomNonce()
	}
	m := &Manager{
		cfg: cfg.withDefaults(), explainer: explainer, nonce: nonce,
		override: newOverrides(
			cfg.SeverityByReason, cfg.SeverityByOwnerKind),
		incidents: make(map[string]*Incident),
		byMember:  make(map[detection.Key]string),
		byRoot:    make(map[string]string),
		former:    make(map[string]string),
		groups:    make(map[string]string),
		left:      make(map[detection.Key]leftNode),
		flips:     make(map[detection.Key]flip),
		changed:   make(map[string]bool),
		resolved:  newResolvedIndex(),
	}
	m.override.nonProd = cfg.NonProduction
	return m
}

// Apply folds one loop iteration into incidents. Cleared findings are
// detached. Then every area the explainer solves again is compared with
// the incidents its failures belong to: each failure's findings move to
// the incident of the cause that now covers them. A raised or changed
// finding outside every area, such as an informational one, belongs to
// its own workload.
//
// s holds the active findings after the transitions. dirty lists the
// entities whose relations, notes or changes moved; the entities of
// the transitions are added to it.
func (m *Manager) Apply(
	s explain.Snapshot, dirty []inventory.EntityID,
	transitions []detection.Transition,
) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.noteStart(s.Now)
	clear(m.toldFails)
	if s.Verifiable == nil {
		s.Verifiable = m.cfg.Verifiable
	}
	if history, ok := s.Model.(inventory.HistoryReader); ok {
		m.model = history
	}
	m.nodesDirty = m.nodesDirty || touchesNode(dirty, transitions)
	m.wave.noteSync(s.Synced)
	m.observeNodes(s.Model, s.Now)
	s, transitions, m.removals = linkLeftovers(s, transitions)
	m.noteLeftovers(s)
	touched := append([]inventory.EntityID(nil), dirty...)
	for _, t := range transitions {
		if t.Kind == detection.Refreshed {
			m.refreshMember(t.Finding)
			continue
		}
		touched = append(touched, t.Finding.Entity)
		if t.Kind == detection.Cleared {
			m.detach(s.Now, t.Finding,
				failingFinding(s.Findings[t.Finding.Entity]))
		}
	}
	placed := map[detection.Key]bool{}
	s.Cures = m.curesKnown(s.Now)
	s.Named = m.namedSignatures()
	for _, area := range m.explainer.Solve(s, touched) {
		m.placeArea(s, area, placed)
	}
	m.placeAlone(s, transitions, placed)
	m.regroupLeftovers(s)
	m.followScaled(s.Now)
	m.noteFormerMoved(s.Now)
	m.recallSuspects(s.Now)
	m.adoptAdvisories(s)
	m.refresh(s.Model, s.Now)
	m.retireOldProblems(s)
	m.logOpened()
	m.observeAttempts(dirty, s.Now)
}

// placeAlone gives the new and changed findings no area placed to their
// own workload.
func (m *Manager) placeAlone(
	s explain.Snapshot, transitions []detection.Transition,
	placed map[detection.Key]bool,
) {
	for _, t := range transitions {
		if t.Kind == detection.Refreshed || t.Kind == detection.Cleared ||
			placed[t.Finding.Key()] {
			continue
		}
		own := placement{root: defaultRoot(s.Model, t.Finding.Entity)}
		m.attach(s.Now, t.Finding, own)
	}
}

// maxTimeline bounds the events an incident keeps. The timeline is
// persisted with the incident and shown to readers, and the oldest events
// of a long-flapping incident say nothing the newest do not.
const maxTimeline = 50

func (inc *Incident) note(at time.Time, text string) {
	inc.noteAbout(at, text, nil)
}

// noteAbout adds an event about one member entity.
func (inc *Incident) noteAbout(
	at time.Time, text string, about *inventory.EntityID,
) {
	if inc.notedAt(at, text, about) {
		return
	}
	inc.Timeline = append(inc.Timeline,
		Event{At: at, Text: text, Entity: about})
	inc.sent.noted++
	if over := len(inc.Timeline) - maxTimeline; over > 0 {
		inc.trimTimeline(over)
	}
}

func describe(id inventory.EntityID) string {
	if id.Namespace == "" {
		return string(id.Kind) + " " + id.Name
	}
	return string(id.Kind) + " " + id.Namespace + "/" + id.Name
}

// maxOccurrences bounds the recurrence history kept per incident.
const maxOccurrences = 30

// appendOccurrence returns a new slice with at appended, keeping the
// most recent maxOccurrences.
func appendOccurrence(times []time.Time, at time.Time) []time.Time {
	times = append(append([]time.Time(nil), times...), at)
	if over := len(times) - maxOccurrences; over > 0 {
		times = append(times[:0:0], times[over:]...)
	}
	return times
}

func ordinal(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return strconv.Itoa(n) + suffix
}

// Incidents returns detached copies of every tracked incident ordered by ID,
// so callers on other goroutines never touch manager state. It copies
// under the lock; the dashboard reads the published View instead.
func (m *Manager) Incidents() []Incident {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshots()
}

// Incident returns a detached copy of the incident with the given ID, or nil
// when no such incident exists. Safe for concurrent use.
func (m *Manager) Incident(id string) *Incident {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.incidents[id]
	if !ok {
		return nil
	}
	snap := p.Snapshot()
	m.relate(&snap)
	return &snap
}

// SettlingUnexplained counts the incidents of namespace that are still
// settling at the notify tier or higher, are standalone and opened at or
// after since: the ones that may join a namespace outage. It reads the
// incidents in place, without copying them, because the announcer asks
// for every candidate announcement of a storm.
func (m *Manager) SettlingUnexplained(
	namespace string, since time.Time,
) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, p := range m.incidents {
		if p.State == Settling && p.Standalone() &&
			p.Root.Namespace == namespace && p.Tier >= Notify &&
			!p.Opened.Before(since) {
			n++
		}
	}
	return n
}

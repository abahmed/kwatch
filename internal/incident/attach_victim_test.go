package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// db crashes and takes mid and front with it. For some seconds the
// solver blames front on mid alone: front stays in db's incident.
func TestAFailureBlamedOnAFellowVictimStaysInItsIncident(t *testing.T) {
	r := newRig(t, Config{})
	pods, tops := map[string]inventory.EntityID{},
		map[string]inventory.EntityID{}
	for _, name := range []string{"db", "mid", "front"} {
		pods[name], tops[name] = workload(r, name)
	}
	crash := func(name string) detection.Finding {
		return sig(pods[name], reasons.CrashLoopBackOff, detection.Warning)
	}
	byDB := tieCause(tops["db"], 0.9, pods["db"], pods["mid"],
		pods["front"])
	for _, pod := range pods {
		r.rule.causes[pod] = byDB
	}
	r.raise(at(0), crash("db"), crash("mid"), crash("front"))
	require.Len(t, r.tick(at(DefaultSettle)), 1)

	r.rule.causes[pods["front"]] = tieCause(tops["mid"], 0.9, pods["front"])
	r.apply(at(4*time.Minute), detection.Changed, crash("front"))

	wantNone(t, r.tick(at(4*time.Minute)))
	assert.Len(t, r.of(tops["db"]).Members, 3)
	assert.Nil(t, r.m.lookup(tops["mid"]), "no second incident")
}

// Two causes told as fitting alike swap places within the first minutes:
// nothing new was learned, so nothing moves.
func TestATieToldAsATieDoesNotSwap(t *testing.T) {
	r := newRig(t, Config{})
	pod, _ := workload(r, "api")
	a, b := cm("cfg-a"), cm("cfg-b")
	tr := &tieRig{rig: r, a: a, b: b,
		api: sig(pod, reasons.CrashLoopBackOff, detection.Warning)}
	r.rule.causes[pod] = tieCause(a, 0.52, pod)
	r.rule.alternatives = map[inventory.EntityID][]explain.Cause{
		pod: {tieCause(b, 0.50, pod)}}
	r.raise(at(0), tr.api)
	require.Len(t, r.tick(at(DefaultSettle)), 1)
	soon := DefaultSettle + explain.TemporalExclusion/2

	tr.rerank(at(soon), tieCause(b, 0.52, pod), tieCause(a, 0.50, pod))

	wantNone(t, tr.tick(at(soon)))
	assert.Len(t, tr.of(a).Members, 1)
}

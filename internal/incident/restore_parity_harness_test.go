package incident

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A restore-parity script plays the same steps twice: once without a
// restart, and once with a restart (Export, then Restore into a new
// rig) before each of its steps. The decisions after the restart must
// be the ones of the run without it.

// parityOp is one step of a parity script: raise or clear findings, or
// only tick; fn changes the model first, when set.
type parityOp struct {
	at   time.Duration
	kind string // raise, clear, tick
	sigs []detection.Finding
	fn   func(r *rig, now time.Time)
}

type paritySetup func(t *testing.T, r *rig) []parityOp

// parityDeliver plays the pipeline's bookkeeping for the decisions of
// one tick: scope, paging and NoteSaid, as deliver.go does.
func parityDeliver(r *rig, ds []Decision) {
	for _, d := range ds {
		id := d.Incident.ID
		if d.Action == Announce {
			r.m.RecordScope(id, true)
		}
		if d.Action != Resolve {
			held := d.Incident.Delivery.PageHeld() && d.Incident.Tier != Page
			if held || d.PagedAlready {
				continue
			}
			r.m.RecordPaged(id, true)
			r.m.RecordPagerTier(id, d.Incident.Tier == Page)
			r.m.NoteSaid(id, d.Incident.Digest)
			continue
		}
		r.m.ClosePageKeys(id)
		if r.m.Paged(id) {
			r.m.RecordPaged(id, false)
		}
	}
}

func parityLine(now time.Time, d Decision) string {
	ack := ""
	if d.Incident.Ack != nil {
		ack = " ack=" + d.Incident.Ack.Note
	}
	id := d.Incident.ID[len(d.Incident.ID)-4:]
	return fmt.Sprintf("%v %v %s id=%s tier=%v rep=%d pagedAlready=%v "+
		"unann=%v%s", now.Sub(t0), d.Action, d.Reason, id, d.Incident.Tier,
		d.Incident.RepeatCount, d.PagedAlready, d.Unannounced, ack)
}

// parityRun plays ops, ticking every step. When restoreAt >= 0 it
// exports and restores into a new rig right before op restoreAt and
// raises the active findings again at that op's time, as the first
// evaluations after a start do. grace is the restore grace.
func parityRun(t *testing.T, setup paritySetup, restoreAt int, step,
	end, grace time.Duration) []string {
	p := &parityPlay{t: t, setup: setup, step: step, grace: grace,
		r: newRig(t, Config{})}
	ops := setup(t, p.r)
	for i, op := range ops {
		p.tickUntil(op.at)
		if i == restoreAt {
			p.restart(ops[:i], op.at)
		}
		if op.fn != nil {
			op.fn(p.r, at(op.at))
		}
		switch op.kind {
		case "raise":
			p.r.raise(at(op.at), op.sigs...)
		case "clear":
			p.r.clear(at(op.at), op.sigs...)
		}
		p.record(at(op.at), p.r.tick(at(op.at)))
		p.last = op.at
	}
	p.tickUntil(end)
	return p.out
}

// parityPlay is the state of one parityRun.
type parityPlay struct {
	t     *testing.T
	setup paritySetup
	r     *rig
	out   []string
	last  time.Duration
	step  time.Duration
	grace time.Duration
}

func (p *parityPlay) record(now time.Time, ds []Decision) {
	parityDeliver(p.r, ds)
	for _, d := range ds {
		p.out = append(p.out, parityLine(now, d))
	}
}

func (p *parityPlay) tickUntil(until time.Duration) {
	for d := p.last + p.step; d < until; d += p.step {
		p.record(at(d), p.r.tick(at(d)))
	}
	p.last = until
}

// restart moves the play to a new rig restored from the old one's
// records at when, after the model-only steps of done. Those are seen
// again a moment before when: kwatch lists the cluster before its first
// evaluation.
func (p *parityPlay) restart(done []parityOp, when time.Duration) {
	recs := p.r.m.Export()
	next := newRig(p.t, Config{})
	p.setup(p.t, next)
	for _, op := range done {
		if op.fn != nil {
			op.fn(next, at(when-time.Second))
		}
	}
	next.m.Restore(recs, at(when+p.grace))
	if p.grace > 0 {
		next.m.SettleGrace(at(when + p.grace/2))
	}
	var active []detection.Finding
	for _, f := range p.r.active {
		active = append(active, f)
	}
	slices.SortFunc(active, func(a, b detection.Finding) int {
		return strings.Compare(a.Entity.String()+a.Reason,
			b.Entity.String()+b.Reason)
	})
	if len(active) > 0 {
		next.raise(at(when), active...)
	}
	p.r = next
	p.out = append(p.out, "--restore--")
}

// parityAfter keeps the decisions at or after from, without their
// times: a restart may delay what follows it (a restore grace, the full
// settle of a failure found at the start), and what comes after moves
// with it. Which decisions are made, and what they say, must not move.
func parityAfter(lines []string, from time.Duration) []string {
	var out []string
	for _, l := range lines {
		if l == "--restore--" {
			continue
		}
		at, rest, _ := strings.Cut(l, " ")
		if d, _ := time.ParseDuration(at); d >= from {
			out = append(out, rest)
		}
	}
	return out
}

// parityCompare reports each restore point whose decisions after it
// differ from the run without a restore, and returns how many do.
func parityCompare(t *testing.T, name string, setup paritySetup,
	step, end, grace time.Duration) int {
	base := parityRun(t, setup, -1, step, end, grace)
	ops := setup(t, newRig(t, Config{}))
	n := 0
	for k := 1; k < len(ops); k++ {
		got := parityRun(t, setup, k, step, end, grace)
		a := parityAfter(base, ops[k].at)
		b := parityAfter(got, ops[k].at)
		if strings.Join(a, "\n") != strings.Join(b, "\n") {
			n++
			t.Logf("%s: a restart before step %d (at %v) diverges\n"+
				"without:\n  %s\nwith:\n  %s", name, k, ops[k].at,
				strings.Join(a, "\n  "), strings.Join(b, "\n  "))
		}
	}
	return n
}

// annotateAck returns a step that sets the ack annotation on the node.
func annotateAck(note string) func(r *rig, now time.Time) {
	return func(r *rig, now time.Time) {
		_, err := r.model.Apply(inventory.Observation{
			Kind: inventory.Observed, Source: kube.ObservationSource,
			At: now, Entity: nodeID(), Attributes: map[string]inventory.Value{
				kube.AttrAck: inventory.Text(note)},
		})
		if err != nil {
			panic(err)
		}
	}
}

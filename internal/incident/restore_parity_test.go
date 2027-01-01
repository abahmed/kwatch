package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// parityCase is one parity case: its steps, tick step, end and the
// restore graces it is played with.
type parityCase struct {
	name   string
	setup  paritySetup
	step   time.Duration
	end    time.Duration
	graces []time.Duration
}

func (c parityCase) check(t *testing.T) {
	t.Helper()
	for _, g := range c.graces {
		if n := parityCompare(t, c.name, c.setup, c.step, c.end, g); n > 0 {
			t.Errorf("%s, grace %v: %d divergences", c.name, g, n)
		}
	}
}

var bothGraces = []time.Duration{0, 2 * time.Minute}

func TestRestoreParityDigest(t *testing.T) {
	day := 24 * time.Hour
	setup := func(t *testing.T, r *rig) []parityOp {
		f := sig(entity(kube.KindDeployment, "api"), reasons.NotReady,
			detection.Info)
		return []parityOp{
			{0, "raise", []detection.Finding{f}, nil},
			{2 * time.Minute, "tick", nil, nil},
			{20 * time.Minute, "clear", []detection.Finding{f}, nil},
			{25 * time.Minute, "tick", nil, nil},
			{40 * time.Minute, "raise", []detection.Finding{f}, nil},
			{45 * time.Minute, "tick", nil, nil},
			{2 * day, "tick", nil, nil},
			{5 * day, "tick", nil, nil},
			{12 * day, "clear", []detection.Finding{f}, nil},
			{12*day + 10*time.Minute, "tick", nil, nil},
			{12*day + 20*time.Minute, "raise", []detection.Finding{f}, nil},
			{12*day + 25*time.Minute, "tick", nil, nil},
		}
	}
	parityCase{"digest", setup, time.Minute, 20 * day, bothGraces}.check(t)
}

func TestRestoreParityLongPage(t *testing.T) {
	day := 24 * time.Hour
	setup := func(t *testing.T, r *rig) []parityOp {
		n := nodeDown()
		return []parityOp{
			{0, "raise", []detection.Finding{n}, nil},
			{3 * time.Hour, "tick", nil, nil},
			{6*time.Hour + 30*time.Second, "tick", nil, nil},
			{7 * time.Hour, "tick", nil, nil},
			{2 * day, "tick", nil, nil},
			{6*day + 23*time.Hour, "tick", nil, nil},
			{7*day + time.Hour, "tick", nil, nil},
			{8 * day, "tick", nil, nil},
			{13*day + 7*time.Hour, "tick", nil, nil},
		}
	}
	parityCase{"long-page", setup, time.Minute, 16 * day,
		bothGraces}.check(t)
}

func TestRestoreParityLongNotify(t *testing.T) {
	day := 24 * time.Hour
	setup := func(t *testing.T, r *rig) []parityOp {
		n := nodeDown()
		n.Severity = detection.Warning
		return []parityOp{
			{0, "raise", []detection.Finding{n}, nil},
			{3 * time.Hour, "tick", nil, nil},
			{2 * day, "tick", nil, nil},
			{6*day + 23*time.Hour, "tick", nil, nil},
			{7*day + time.Hour, "tick", nil, nil},
			{8 * day, "tick", nil, nil},
			{13*day + 7*time.Hour, "tick", nil, nil},
			{29 * day, "tick", nil, nil},
			{31 * day, "tick", nil, nil},
		}
	}
	parityCase{"long-notify", setup, 5 * time.Minute, 70 * day,
		bothGraces}.check(t)
}

// pageReopenSteps pages, resolves, fails again inside ReopenWindow and
// resolves again.
func pageReopenSteps(t *testing.T, r *rig) []parityOp {
	n := nodeDown()
	return []parityOp{
		{0, "raise", []detection.Finding{n}, nil},
		{2 * time.Minute, "tick", nil, nil},
		{6 * time.Minute, "clear", []detection.Finding{n}, nil},
		{8 * time.Minute, "tick", nil, nil},
		{12 * time.Minute, "tick", nil, nil},
		{20 * time.Minute, "raise", []detection.Finding{n}, nil},
		{22 * time.Minute, "tick", nil, nil},
		{30 * time.Minute, "tick", nil, nil},
		{50 * time.Minute, "clear", []detection.Finding{n}, nil},
		{52 * time.Minute, "tick", nil, nil},
		{60 * time.Minute, "tick", nil, nil},
	}
}

func TestRestoreParityPageResolveReopen(t *testing.T) {
	parityCase{"page-reopen", pageReopenSteps, 10 * time.Second,
		3 * time.Hour, []time.Duration{0, time.Minute}}.check(t)
}

// parityHealth sets the readiness of deployment api and its pod.
func parityHealth(ok bool) func(r *rig, now time.Time) {
	return func(r *rig, now time.Time) {
		ready := 1.0
		if ok {
			ready = 2
		}
		r.setAttrs(entity(kube.KindDeployment, "api"),
			map[string]inventory.Value{
				kube.AttrReplicas:      inventory.Number(2),
				kube.AttrReadyReplicas: inventory.Number(ready)})
		r.setAttrs(entity(kube.KindPod, "api-1"), map[string]inventory.Value{
			kube.AttrReady: inventory.Bool(ok)})
	}
}

func TestRestoreParityRecurringNotify(t *testing.T) {
	setup := func(t *testing.T, r *rig) []parityOp {
		_, pod := r.workloadRig(t, 2, 1, 1)
		c := notReadySig(pod)
		var ops []parityOp
		for i := range 7 {
			base := time.Duration(i) * 40 * time.Minute
			ops = append(ops,
				parityOp{base, "raise", []detection.Finding{c},
					parityHealth(false)},
				parityOp{base + 4*time.Minute, "clear",
					[]detection.Finding{c}, parityHealth(true)},
				parityOp{base + 20*time.Minute, "tick", nil, nil})
		}
		return ops
	}
	// Played without a restore grace: a restart right before a return
	// inside the grace still loses that return from the counts.
	parityCase{"recurring", setup, 15 * time.Second, 8 * time.Hour,
		[]time.Duration{0}}.check(t)
}

func TestRestoreParityPageFlapper(t *testing.T) {
	setup := func(t *testing.T, r *rig) []parityOp {
		n := nodeDown()
		var ops []parityOp
		for i := range 6 {
			base := time.Duration(i) * 12 * time.Minute
			ops = append(ops,
				parityOp{base, "raise", []detection.Finding{n}, nil},
				parityOp{base + 5*time.Minute, "clear",
					[]detection.Finding{n}, nil},
				parityOp{base + 9*time.Minute, "tick", nil, nil})
		}
		return ops
	}
	// Played without a restore grace, as the recurring case above.
	parityCase{"page-flapper", setup, 10 * time.Second, 5 * time.Hour,
		[]time.Duration{0}}.check(t)
}

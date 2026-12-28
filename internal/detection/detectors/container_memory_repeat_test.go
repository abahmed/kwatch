package detectors

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// killedRun is a container that backs off after a run which ended at the
// given time with the given reason and exit code.
func killedRun(
	at time.Time, reason string, code float64,
) map[string]inventory.Value {
	return map[string]inventory.Value{
		kube.AttrState:        inventory.Text("waiting"),
		kube.AttrStateReason:  inventory.Text(reasons.CrashLoopBackOff),
		kube.AttrRestarts:     inventory.Number(3),
		kube.AttrLastReason:   inventory.Text(reason),
		kube.AttrLastExitCode: inventory.Number(code),
		kube.AttrLastFinished: inventory.Time(at),
	}
}

// The runtime may record OOMKilled for one run and a bare 137 for the
// next: the container is still named by its memory kill, until a run
// ends in another way.
func TestAMemoryKillStaysTheReasonOfTheKillsAfterIt(t *testing.T) {
	for _, tt := range []struct {
		name   string
		first  string
		reason string
		code   float64
		later  time.Duration
		want   bool
	}{
		{"killed again", reasons.OOMKilled, "Error", 137, 0, true},
		{"exits by itself", reasons.OOMKilled, "Error", 1, 0, false},
		{"never killed for memory", "Error", "Error", 137, 0, false},
		{"killed long ago", reasons.OOMKilled, "Error", 137,
			time.Hour, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := inventory.NewModel(inventory.Options{})
			id := inventory.EntityID{Kind: kube.KindContainer,
				Namespace: "default", Name: "pod-1/app"}
			r := detection.NewRegistry(nil, Container{})
			put(m, id, t0, killedRun(t0, tt.first, 137))
			r.Evaluate(m, t0, id)
			at := t0.Add(time.Minute)
			put(m, id, at, killedRun(at, tt.reason, tt.code))
			got := r.Evaluate(m, at.Add(tt.later), id).Findings
			named := len(got) == 1 && got[0].Reason == reasons.OOMKilled
			if named != tt.want {
				t.Fatalf("memory kill = %v, want %v: %+v", named,
					tt.want, got)
			}
		})
	}
}

// An init container reads the same way: OOMKilled for one run, a bare
// 137 for the next, reported while it is terminated.
func TestAMemoryKillStaysTheReasonOfAnInitContainer(t *testing.T) {
	ended := func(at time.Time, reason string) map[string]inventory.Value {
		return map[string]inventory.Value{
			kube.AttrInit:        inventory.Bool(true),
			kube.AttrState:       inventory.Text("terminated"),
			kube.AttrStateReason: inventory.Text(reason),
			kube.AttrExitCode:    inventory.Number(137),
			kube.AttrFinished:    inventory.Time(at),
		}
	}
	for first, want := range map[string]string{
		reasons.OOMKilled: reasons.OOMKilled,
		"Error":           reasons.InitContainerError,
	} {
		t.Run(first, func(t *testing.T) {
			m := inventory.NewModel(inventory.Options{})
			id := inventory.EntityID{Kind: kube.KindContainer,
				Namespace: "default", Name: "pod-1/warm"}
			r := detection.NewRegistry(nil, Container{})
			put(m, id, t0, ended(t0, first))
			r.Evaluate(m, t0, id)
			at := t0.Add(time.Minute)
			put(m, id, at, ended(at, "Error"))
			got := r.Evaluate(m, at, id).Findings
			if len(got) != 1 || got[0].Reason != want {
				t.Fatalf("want one %s finding: %+v", want, got)
			}
		})
	}
}

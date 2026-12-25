package kube_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// jobRig is a crash-log round over a fake clientset that records, for
// each log read, whether it asked for the previous run.
type jobRig struct {
	*crashRig
	keep     *kube.LogKeep
	previous []bool
}

func newJobRig(t *testing.T, current bool) *jobRig {
	t.Helper()
	r := &jobRig{crashRig: newCrashRig(t), keep: kube.NewLogKeep()}
	client := fake.NewSimpleClientset(pod("job-1"))
	client.PrependReactor("get", "pods",
		func(a ktesting.Action) (bool, runtime.Object, error) {
			g, ok := a.(ktesting.GenericAction)
			if ok && a.GetSubresource() == "log" {
				opts, _ := g.GetValue().(*corev1.PodLogOptions)
				r.previous = append(r.previous, opts.Previous)
			}
			return false, nil, nil
		})
	logs := kube.LogReader{Client: client}
	cfg := kube.CrashLogConfig{Logs: logs, Model: r.model,
		Now: fixedTime, Keep: r.keep,
		Submit: func(_ context.Context, o ...inventory.Observation) {
			r.submitted = append(r.submitted, o...)
		}}
	if current {
		cfg.Current = logs
	}
	r.round = kube.NewCrashLogRound(cfg)
	return r
}

// stopped adds a container of pod job-1 that terminated with code and
// was never restarted.
func (r *jobRig) stopped(
	t *testing.T, name string, code float64,
) inventory.EntityID {
	t.Helper()
	id := kube.ContainerID(testNamespace, "job-1", name)
	r.apply(t, id, map[string]inventory.Value{
		kube.AttrRestarts:    inventory.Number(0),
		kube.AttrState:       inventory.Text("terminated"),
		kube.AttrStateReason: inventory.Text("Error"),
		kube.AttrExitCode:    inventory.Number(code),
		kube.AttrFinished:    inventory.Time(fixedTime()),
	})
	return id
}

// A Job's pod that failed is not restarted, so it has no previous run:
// its current run is read once, when the round sees the failure, and
// its lines are kept for when the pod and its Job are gone.
func TestCrashLogRoundReadsAFailedJobPodOnce(t *testing.T) {
	r := newJobRig(t, true)
	id := r.stopped(t, "main", 1)

	r.round.Round(context.Background())
	r.round.Round(context.Background())

	assert.Equal(t, []bool{false}, r.previous,
		"one read, of the run that failed")
	kept := r.keep.OfPod(inventory.CoreID(kube.KindPod, testNamespace,
		"job-1"), fixedTime().Add(time.Hour))
	require.Len(t, kept, 1)
	assert.Equal(t, id, kept[0].Container)
	assert.False(t, kept[0].Previous)
	assert.Equal(t, []string{"fake logs"}, kept[0].Lines)
	require.Len(t, r.submitted, 1)
	assert.Equal(t, id, r.submitted[0].Entity)
}

// A container that completed, and a failed one without a current-run
// reader, are not read.
func TestCrashLogRoundSkipsCompletedAndUnreadableRuns(t *testing.T) {
	done := newJobRig(t, true)
	done.stopped(t, "main", 0)
	done.round.Round(context.Background())
	assert.Empty(t, done.previous, "a completed run is no failure")

	blind := newJobRig(t, false)
	blind.stopped(t, "main", 1)
	blind.round.Round(context.Background())
	assert.Empty(t, blind.previous)
	assert.Empty(t, blind.keep.OfPod(inventory.CoreID(kube.KindPod,
		testNamespace, "job-1"), fixedTime()))
}

// A crash-looping container's previous run is kept too, as previous.
func TestCrashLogRoundKeepsThePreviousRunOfACrash(t *testing.T) {
	r := newJobRig(t, true)
	id := kube.ContainerID(testNamespace, "job-1", "app")
	r.apply(t, id, map[string]inventory.Value{
		kube.AttrRestarts:     inventory.Number(3),
		kube.AttrState:        inventory.Text("waiting"),
		kube.AttrStateReason:  inventory.Text("CrashLoopBackOff"),
		kube.AttrLastExitCode: inventory.Number(1),
	})

	r.round.Round(context.Background())

	assert.Equal(t, []bool{true}, r.previous)
	kept := r.keep.OfPod(inventory.CoreID(kube.KindPod, testNamespace,
		"job-1"), fixedTime())
	require.Len(t, kept, 1)
	assert.True(t, kept[0].Previous)
}

// A Deployment's container seen terminated before its first restart is
// read as its current run; after the restart the same run is its
// previous one, and it is not read again.
func TestCrashLogRoundReadsAFirstCrashOnceAcrossItsRestart(t *testing.T) {
	r := newJobRig(t, true)
	id := r.stopped(t, "app", 1)
	r.round.Round(context.Background())

	r.restarted(t, id, 1, fixedTime())
	r.round.Round(context.Background())

	assert.Equal(t, []bool{false}, r.previous, "one read of the one run")

	r.restarted(t, id, 2, fixedTime().Add(time.Minute))
	r.round.Round(context.Background())

	assert.Equal(t, []bool{false, true}, r.previous,
		"the next crash is a new run")
}

// A container stopped between two restarts is read as its current run: the
// kubelet no longer has the run before it.
func TestCrashLogRoundReadsTheRunThatJustEnded(t *testing.T) {
	r := newJobRig(t, true)
	id := kube.ContainerID(testNamespace, "job-1", "app")
	r.apply(t, id, map[string]inventory.Value{
		kube.AttrRestarts:     inventory.Number(1),
		kube.AttrState:        inventory.Text("terminated"),
		kube.AttrStateReason:  inventory.Text("Error"),
		kube.AttrExitCode:     inventory.Number(1),
		kube.AttrFinished:     inventory.Time(fixedTime()),
		kube.AttrLastExitCode: inventory.Number(1),
		kube.AttrLastFinished: inventory.Time(
			fixedTime().Add(-time.Minute)),
	})

	r.round.Round(context.Background())

	assert.Equal(t, []bool{false}, r.previous)
}

// restarted sets container id running again after its restarts-th
// restart, its last run having failed at finished.
func (r *jobRig) restarted(
	t *testing.T, id inventory.EntityID, restarts float64,
	finished time.Time,
) {
	t.Helper()
	r.apply(t, id, map[string]inventory.Value{
		kube.AttrRestarts:     inventory.Number(restarts),
		kube.AttrState:        inventory.Text("running"),
		kube.AttrLastExitCode: inventory.Number(1),
		kube.AttrLastFinished: inventory.Time(finished),
	})
}

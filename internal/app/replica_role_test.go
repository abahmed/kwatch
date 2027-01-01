package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	k8stesting "k8s.io/client-go/testing"
)

func ownedBySet(p *corev1.Pod) bool { return ownedBy(p, dutyUID) }

func TestPlanRolesLabelsTheLeaderAndItsStandbys(t *testing.T) {
	foreign := setPod(3)
	foreign.OwnerReferences[0].UID = "other-set"
	legacy := setPod(4)
	legacy.OwnerReferences = nil
	cases := map[string]struct {
		pods    []corev1.Pod
		wrote   map[types.UID]string
		want    []string
		removed bool
	}{
		"fresh pods": {pods: []corev1.Pod{setPod(0), setPod(1)},
			want: []string{"kwatch-0=leader", "kwatch-1=standby"}},
		"labels already right": {pods: []corev1.Pod{
			setPod(0, labeled(roleLeader)),
			setPod(1, labeled(roleStandby))}},
		"a former leader": {pods: []corev1.Pod{
			setPod(0, labeled(roleLeader)),
			setPod(1, labeled(roleLeader))},
			want: []string{"kwatch-1=standby"}},
		"other workloads and stopping pods": {pods: []corev1.Pod{
			setPod(0, labeled(roleLeader)), foreign, legacy,
			setPod(2, stopping(dutyNow, 150))}},
		"a label stripped": {pods: []corev1.Pod{
			setPod(0, labeled(roleLeader)), setPod(1)},
			wrote:   map[types.UID]string{"uid-kwatch-1": roleStandby},
			want:    []string{"kwatch-1=standby"},
			removed: true},
		"a new pod of the same name": {pods: []corev1.Pod{
			setPod(0, labeled(roleLeader)), setPod(1)},
			wrote: map[types.UID]string{"old-uid": roleStandby},
			want:  []string{"kwatch-1=standby"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			patches, removed := planRoles("kwatch-0", ownedBySet,
				c.pods, c.wrote)
			var got []string
			for _, p := range patches {
				got = append(got, p.pod+"="+p.role)
			}
			assert.Equal(t, c.want, got)
			assert.Equal(t, c.removed, removed)
		})
	}
}

func listPods(t *testing.T, w *roleWriter) []corev1.Pod {
	t.Helper()
	list, err := w.pods.List(context.Background(), metav1.ListOptions{})
	require.NoError(t, err)
	return list.Items
}

func TestRoleWriterKeepsTheLabels(t *testing.T) {
	client := dutyClient([]corev1.Pod{setPod(0, labeled(roleStandby)),
		setPod(1, labeled(roleLeader))})
	h := &healthLog{}
	w := newRoleWriter(client.CoreV1().Pods(dutyNS), "kwatch-0",
		ownedBySet, h)
	ctx := context.Background()

	w.apply(ctx, listPods(t, w))
	pods := listPods(t, w)
	assert.Equal(t, roleLeader, pods[0].Labels[roleLabelKey])
	assert.Equal(t, roleStandby, pods[1].Labels[roleLabelKey])
	assert.Equal(t, dutySet, pods[1].Labels[instanceLabel],
		"a merge patch keeps the other labels")
	reason, ok := h.reason(roleComponent)
	assert.True(t, ok)
	assert.Empty(t, reason)

	patches := len(actions(client, "patch", "pods"))
	w.apply(ctx, listPods(t, w))
	assert.Len(t, actions(client, "patch", "pods"), patches,
		"nothing to write when the labels are right")
}

func TestRoleWriterSaysWhenALabelIsStripped(t *testing.T) {
	client := dutyClient([]corev1.Pod{setPod(0), setPod(1)})
	h := &healthLog{}
	w := newRoleWriter(client.CoreV1().Pods(dutyNS), "kwatch-0",
		ownedBySet, h)
	ctx := context.Background()
	w.apply(ctx, listPods(t, w))

	pods := listPods(t, w)
	delete(pods[1].Labels, roleLabelKey)
	w.apply(ctx, pods)
	reason, _ := h.reason(roleComponent)
	assert.Equal(t, reasonRoleLabelRemoved, reason)
	assert.Equal(t, roleStandby, listPods(t, w)[1].Labels[roleLabelKey],
		"written again")

	w.apply(ctx, listPods(t, w))
	reason, _ = h.reason(roleComponent)
	assert.Empty(t, reason, "back to running once the label stays")
}

func TestRoleWriterNeverFailsOnARefusal(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"forbidden": {forbidden("pods"), reasonRoleLabelForbidden},
		"gone":      {apierrors.NewNotFound(corev1.Resource("pods"), "x"), ""},
		"transient": {errors.New("connection reset"), ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			client := dutyClient([]corev1.Pod{setPod(0)})
			client.PrependReactor("patch", "pods",
				func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, c.err
				})
			h := &healthLog{}
			w := newRoleWriter(client.CoreV1().Pods(dutyNS), "kwatch-0",
				ownedBySet, h)
			w.apply(context.Background(), listPods(t, w))
			reason, ok := h.reason(roleComponent)
			assert.True(t, ok)
			assert.Equal(t, c.want, reason)
		})
	}
}

// noWait is an after that fires at once.
func noWait(time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	ch <- dutyNow
	return ch
}

func TestStandDownRelabelsAFormerLeader(t *testing.T) {
	client := dutyClient([]corev1.Pod{setPod(1, labeled(roleLeader))})
	pods := client.CoreV1().Pods(dutyNS)
	assert.Empty(t, standDown(context.Background(), pods, "kwatch-1",
		noWait))
	pod, err := pods.Get(context.Background(), "kwatch-1",
		metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, roleStandby, pod.Labels[roleLabelKey])
}

func TestStandDownLeavesOtherLabelsAlone(t *testing.T) {
	for _, mods := range [][]func(*corev1.Pod){
		{labeled(roleStandby)}, nil} {
		client := dutyClient([]corev1.Pod{setPod(1, mods...)})
		assert.Empty(t, standDown(context.Background(),
			client.CoreV1().Pods(dutyNS), "kwatch-1", noWait))
		assert.Empty(t, actions(client, "patch", "pods"))
	}
}

func TestStandDownReportsARefusal(t *testing.T) {
	client := dutyClient([]corev1.Pod{setPod(1, labeled(roleLeader))})
	refuse(client, "patch", "pods")
	assert.Equal(t, reasonRoleLabelForbidden, standDown(
		context.Background(), client.CoreV1().Pods(dutyNS), "kwatch-1",
		noWait))
}

func TestStandDownTriesABoundedNumberOfTimes(t *testing.T) {
	client := dutyClient(nil)
	client.PrependReactor("get", "pods",
		func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("connection reset")
		})
	assert.Empty(t, standDown(context.Background(),
		client.CoreV1().Pods(dutyNS), "kwatch-1", noWait))
	assert.Len(t, actions(client, "get", "pods"), standDownTries)
}

func TestStandDownStopsWhenCanceled(t *testing.T) {
	client := dutyClient(nil)
	client.PrependReactor("get", "pods",
		func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("connection reset")
		})
	ctx, cancel := context.WithCancel(context.Background())
	never := func(time.Duration) <-chan time.Time {
		cancel()
		return nil
	}
	assert.Empty(t, standDown(ctx, client.CoreV1().Pods(dutyNS),
		"kwatch-1", never))
	assert.Len(t, actions(client, "get", "pods"), 1)
}

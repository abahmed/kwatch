package app

import (
	"context"
	"encoding/json"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/klog/v2"
)

// The leader keeps the label kwatch.dev/role on the pods of its
// StatefulSet, so `kubectl get pods -L kwatch.dev/role` and a Service
// that selects role=leader find it. The label only informs: a pod whose
// label cannot be written still leads or follows.
const (
	roleLabelKey = "kwatch.dev/role"
	roleLeader   = "leader"
	roleStandby  = "standby"
	// roleComponent is the health component of the label.
	roleComponent = "replica_role_label"
	// reasonRoleLabelForbidden: the API refused a label write.
	reasonRoleLabelForbidden = "role_label_forbidden"
	// reasonRoleLabelRemoved: a label this leader wrote is gone from the
	// same pod, so something in the cluster strips it.
	reasonRoleLabelRemoved = "role_label_removed"
	roleWriteTimeout       = 10 * time.Second
	// standDownTries bounds the relabel of a pod that follows again.
	standDownTries = 3
	standDownPause = 5 * time.Second
)

// rolePatch is one label write: pod (with uid) gets role.
type rolePatch struct {
	pod  string
	uid  types.UID
	role string
}

// planRoles is what the leader self writes: itself leader and every
// other live member pod standby. removed is set when a label wrote
// recorded on a pod is gone from that same pod.
func planRoles(
	self string, member func(*corev1.Pod) bool, pods []corev1.Pod,
	wrote map[types.UID]string,
) (patches []rolePatch, removed bool) {
	for i := range pods {
		pod := &pods[i]
		if pod.DeletionTimestamp != nil || !member(pod) {
			continue
		}
		want := roleStandby
		if pod.Name == self {
			want = roleLeader
		}
		have := pod.Labels[roleLabelKey]
		if have == "" && wrote[pod.UID] != "" {
			removed = true
		}
		if have != want {
			patches = append(patches,
				rolePatch{pod: pod.Name, uid: pod.UID, role: want})
		}
	}
	return patches, removed
}

// ownedBy reports whether owner is the pod's controller.
func ownedBy(pod *corev1.Pod, owner types.UID) bool {
	ref := metav1.GetControllerOf(pod)
	return owner != "" && ref != nil && ref.UID == owner
}

// roleWriter keeps the labels while this pod leads.
type roleWriter struct {
	pods   corev1client.PodInterface
	self   string
	member func(*corev1.Pod) bool
	health dutyHealth
	// wrote is the role last written per pod UID, for the pods listed.
	wrote map[types.UID]string
}

func newRoleWriter(
	pods corev1client.PodInterface, self string,
	member func(*corev1.Pod) bool, health dutyHealth,
) *roleWriter {
	return &roleWriter{pods: pods, self: self, member: member,
		health: health, wrote: map[types.UID]string{}}
}

// apply writes what planRoles asks for and reports the label's health.
func (w *roleWriter) apply(ctx context.Context, pods []corev1.Pod) {
	patches, removed := planRoles(w.self, w.member, pods, w.wrote)
	w.forget(pods)
	reason := ""
	if removed {
		reason = reasonRoleLabelRemoved
	}
	for _, p := range patches {
		err := patchRole(ctx, w.pods, p.pod, p.role)
		switch {
		case err == nil:
			w.wrote[p.uid] = p.role
		case apierrors.IsForbidden(err):
			reason = reasonRoleLabelForbidden
		case !apierrors.IsNotFound(err):
			klog.V(2).InfoS("could not write the role label",
				"component", "replica", "operation", "role_label",
				"pod", p.pod, "err", err)
		}
	}
	reportDuty(w.health, roleComponent, reason)
}

// forget drops what was written on pods no longer listed.
func (w *roleWriter) forget(pods []corev1.Pod) {
	live := make(map[types.UID]bool, len(pods))
	for i := range pods {
		live[pods[i].UID] = true
	}
	for uid := range w.wrote {
		if !live[uid] {
			delete(w.wrote, uid)
		}
	}
}

// patchRole merge-patches the role label of one pod.
func patchRole(
	ctx context.Context, pods corev1client.PodInterface, name, role string,
) error {
	body, err := json.Marshal(map[string]any{"metadata": map[string]any{
		"labels": map[string]string{roleLabelKey: role}}})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, roleWriteTimeout)
	defer cancel()
	_, err = pods.Patch(ctx, name, types.MergePatchType, body,
		metav1.PatchOptions{})
	return err
}

// standDown relabels self standby while it still says leader: a pod
// that led and follows again. It tries a few times and returns the
// health reason, "" when the label is right or could not be read.
func standDown(
	ctx context.Context, pods corev1client.PodInterface, self string,
	after func(time.Duration) <-chan time.Time,
) string {
	for try := 1; ; try++ {
		reason, done := standDownOnce(ctx, pods, self)
		if done || try == standDownTries {
			return reason
		}
		select {
		case <-ctx.Done():
			return ""
		case <-after(standDownPause):
		}
	}
}

// standDownOnce is one attempt; done is false when it may be retried.
func standDownOnce(
	ctx context.Context, pods corev1client.PodInterface, self string,
) (reason string, done bool) {
	getCtx, cancel := context.WithTimeout(ctx, roleWriteTimeout)
	pod, err := pods.Get(getCtx, self, metav1.GetOptions{})
	cancel()
	if err == nil {
		if pod.Labels[roleLabelKey] != roleLeader {
			return "", true
		}
		err = patchRole(ctx, pods, self, roleStandby)
	}
	switch {
	case err == nil:
		return "", true
	case apierrors.IsForbidden(err):
		return reasonRoleLabelForbidden, true
	case apierrors.IsNotFound(err) || ctx.Err() != nil:
		return "", true
	}
	klog.V(2).InfoS("could not relabel this pod standby",
		"component", "replica", "operation", "role_label",
		"pod", self, "err", err)
	return "", false
}

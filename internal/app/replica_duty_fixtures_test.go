package app

import (
	"errors"
	"strconv"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// The replica duties' tests run against StatefulSet "kwatch" in
// namespace "kwatch".
const (
	dutyNS  = "kwatch"
	dutySet = "kwatch"
	dutyUID = types.UID("set-uid")
)

var dutyNow = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

// setPod is pod n of the test StatefulSet, running on node-n.
func setPod(n int, mods ...func(*corev1.Pod)) corev1.Pod {
	name := dutySet + "-" + strconv.Itoa(n)
	yes := true
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: dutyNS,
			UID:    types.UID("uid-" + name),
			Labels: map[string]string{instanceLabel: dutySet},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1", Kind: "StatefulSet",
				Name: dutySet, UID: dutyUID, Controller: &yes}}},
		Spec: corev1.PodSpec{NodeName: "node-" + strconv.Itoa(n),
			Volumes: []corev1.Volume{claimVolume(claimName(dutySet, n))}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning},
	}
	for _, mod := range mods {
		mod(&pod)
	}
	return pod
}

func claimVolume(claim string) corev1.Volume {
	return corev1.Volume{Name: "data", VolumeSource: corev1.VolumeSource{
		PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
			ClaimName: claim}}}
}

// labeled sets the role label.
func labeled(role string) func(*corev1.Pod) {
	return func(p *corev1.Pod) { p.Labels[roleLabelKey] = role }
}

// unschedulable makes the pod wait since then on a volume node
// affinity conflict.
func unschedulable(since time.Time) func(*corev1.Pod) {
	return func(p *corev1.Pod) {
		p.Spec.NodeName = ""
		p.Status.Phase = corev1.PodPending
		p.Status.Conditions = []corev1.PodCondition{{
			Type: corev1.PodScheduled, Status: corev1.ConditionFalse,
			Reason:             corev1.PodReasonUnschedulable,
			LastTransitionTime: metav1.NewTime(since),
			Message: "0/3 nodes are available: 3 node(s) had volume " +
				"node affinity conflict."}}
	}
}

// scheduledPending makes the pod scheduled since then and still
// Pending.
func scheduledPending(since time.Time) func(*corev1.Pod) {
	return func(p *corev1.Pod) {
		p.Status.Phase = corev1.PodPending
		p.Status.Conditions = []corev1.PodCondition{{
			Type: corev1.PodScheduled, Status: corev1.ConditionTrue,
			LastTransitionTime: metav1.NewTime(since)}}
	}
}

// stopping makes the pod asked to stop at asked with grace seconds.
func stopping(asked time.Time, grace int64) func(*corev1.Pod) {
	return func(p *corev1.Pod) {
		end := metav1.NewTime(asked.Add(time.Duration(grace) * time.Second))
		p.DeletionTimestamp, p.DeletionGracePeriodSeconds = &end, &grace
	}
}

// dutyNode is a node in zone, Ready or not since then.
func dutyNode(name, zone string, ready bool, since time.Time) *corev1.Node {
	status := corev1.ConditionFalse
	if ready {
		status = corev1.ConditionTrue
	}
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name,
		Labels: map[string]string{}},
		Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{
			Type: corev1.NodeReady, Status: status,
			LastTransitionTime: metav1.NewTime(since)}}}}
	if zone != "" {
		node.Labels[corev1.LabelTopologyZone] = zone
	}
	return node
}

// dutyClaim is the claim of ordinal n.
func dutyClaim(n int) *corev1.PersistentVolumeClaim {
	name := claimName(dutySet, n)
	return &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: dutyNS, UID: types.UID("uid-" + name)}}
}

// dutyClient is a fake API holding pods and objects.
func dutyClient(pods []corev1.Pod, objects ...runtime.Object) *fake.Clientset {
	for i := range pods {
		objects = append(objects, &pods[i])
	}
	return fake.NewClientset(objects...)
}

// refuse makes the fake API refuse verb on resource.
func refuse(client *fake.Clientset, verb, resource string) {
	client.PrependReactor(verb, resource,
		func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, forbidden(resource)
		})
}

func forbidden(resource string) error {
	return apierrors.NewForbidden(schema.GroupResource{Resource: resource},
		"", errors.New("denied"))
}

// actions are the fake API's verb actions on resource.
func actions(
	client *fake.Clientset, verb, resource string,
) []k8stesting.Action {
	var out []k8stesting.Action
	for _, a := range client.Actions() {
		if a.GetVerb() == verb && a.GetResource().Resource == resource {
			out = append(out, a)
		}
	}
	return out
}

// healthLog records what the duties report.
type healthLog struct {
	mu      sync.Mutex
	reasons map[string]string
	cleared []string
}

func (h *healthLog) SetComponentStatus(
	name, state, reason string, available bool,
) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.reasons == nil {
		h.reasons = map[string]string{}
	}
	if (state == "running") != available {
		panic("a duty reported " + state + " with the wrong availability")
	}
	h.reasons[name] = reason
}

func (h *healthLog) ClearComponentStatus(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.reasons, name)
	h.cleared = append(h.cleared, name)
}

// reason is the component's last reason; ok is false when unreported.
func (h *healthLog) reason(name string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.reasons[name]
	return r, ok
}

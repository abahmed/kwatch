package app

import (
	"context"
	"os"
	"regexp"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/kubeclient"
)

// ownWorkload is kwatch's own workload: its rollouts are kwatch
// restarting, and its pods waiting at start are expected.
type ownWorkload struct {
	// kind is kube.KindStatefulSet or kube.KindDeployment; "" unknown.
	kind inventory.Kind
	name string
}

// ownWorkload is the workload this pod belongs to, from its owner
// reference, else from its name.
func (t replicaTopology) ownWorkload() ownWorkload {
	switch {
	case t.set != "":
		return ownWorkload{kind: kube.KindStatefulSet, name: t.set}
	case t.deployment != "":
		return ownWorkload{kind: kube.KindDeployment, name: t.deployment}
	}
	return ownWorkload{}
}

// apiKind is the workload's kind as the API names it.
func (w ownWorkload) apiKind() string {
	if w.kind == kube.KindStatefulSet {
		return "StatefulSet"
	}
	return "Deployment"
}

// resolveTopology reads this pod to find its place. A failed read falls
// back to the pod's name and environment.
func resolveTopology(
	ctx context.Context, client kubernetes.Interface,
) replicaTopology {
	t := replicaTopology{namespace: kubeclient.GetNamespace(),
		pod: os.Getenv("POD_NAME"), ordinal: -1,
		revision: os.Getenv(podRevisionEnv),
		flagged:  os.Getenv("KWATCH_STANDBY") != ""}
	if t.pod == "" {
		return t
	}
	pod, err := readOwnPod(ctx, client, t.namespace, t.pod)
	if err != nil {
		klog.V(2).InfoS("own pod unreadable; its name says where it is",
			"component", "replica", "reason", err.Error())
		t.fromName()
		return t
	}
	t.fromPod(pod)
	return t
}

func readOwnPod(
	ctx context.Context, client kubernetes.Interface, namespace, name string,
) (*corev1.Pod, error) {
	if client == nil {
		return nil, errNoClient
	}
	ctx, cancel := context.WithTimeout(ctx, peerReadTimeout)
	defer cancel()
	return client.CoreV1().Pods(namespace).Get(ctx, name,
		metav1.GetOptions{})
}

// fromPod reads the controller and labels of this pod.
func (t *replicaTopology) fromPod(pod *corev1.Pod) {
	t.instance = pod.Labels[instanceLabel]
	if t.revision == "" {
		t.revision = pod.Labels[revisionLabel]
	}
	owner := metav1.GetControllerOf(pod)
	switch {
	case owner != nil && owner.Kind == "StatefulSet":
		t.set, t.setUID = owner.Name, owner.UID
		t.ordinal = podOrdinal(t.pod, t.set, pod.Labels[podIndexLabel])
	case owner != nil && owner.Kind == "ReplicaSet":
		t.deployment = deploymentOf(owner.Name, pod.Labels[templateLabel])
	default:
		t.fromName()
	}
}

// fromName guesses from the name alone.
func (t *replicaTopology) fromName() {
	t.set, t.ordinal = setOfPod(t.pod)
	if t.set == "" {
		t.deployment = deploymentOfPod(t.pod)
	}
}

// setOfPod is the StatefulSet and ordinal of a pod of the v2.1
// StatefulSet, from its name; "" and -1 otherwise. Only that pod has a
// revision (or index) to put in the variables: they are empty on the
// legacy Deployment seat and unset on a v2.0 pod.
func setOfPod(pod string) (string, int) {
	indexed := os.Getenv(podIndexEnv) != ""
	revised := os.Getenv(podRevisionEnv) != ""
	i := strings.LastIndexByte(pod, '-')
	if !indexed && !revised || i <= 0 {
		return "", -1
	}
	set := pod[:i]
	if ordinal := podOrdinal(pod, set, ""); ordinal >= 0 {
		return set, ordinal
	}
	return "", -1
}

// podOrdinal is the pod's index in set: KWATCH_POD_INDEX, the pod-index
// label, else the name's suffix; -1 when none says.
func podOrdinal(pod, set, label string) int {
	for _, text := range []string{os.Getenv(podIndexEnv), label,
		strings.TrimPrefix(pod, set+"-")} {
		if n, err := strconv.Atoi(text); err == nil && n >= 0 {
			return n
		}
	}
	return -1
}

// deploymentOf is the Deployment of a ReplicaSet: its name less the
// template hash.
func deploymentOf(replicaSet, hash string) string {
	if hash != "" && strings.HasSuffix(replicaSet, "-"+hash) {
		return strings.TrimSuffix(replicaSet, "-"+hash)
	}
	if i := strings.LastIndexByte(replicaSet, '-'); i > 0 {
		return replicaSet[:i]
	}
	return replicaSet
}

// generatedSuffix is what a controller appends to a workload's name: a
// ReplicaSet's template hash, a pod's random suffix.
var generatedSuffix = regexp.MustCompile(`^[a-z0-9]{4,10}$`)

// deploymentOfPod is the Deployment of a pod named by its Deployment's
// ReplicaSet ("kwatch-5569b48575-bmfbl" is "kwatch"), or "" when the
// name does not look like one.
func deploymentOfPod(pod string) string {
	parts := strings.Split(pod, "-")
	if len(parts) < 3 || !generatedSuffix.MatchString(parts[len(parts)-1]) ||
		!generatedSuffix.MatchString(parts[len(parts)-2]) {
		return ""
	}
	return strings.Join(parts[:len(parts)-2], "-")
}

// dashboardKind is the kubectl resource of kwatch's own workload, for
// the logs command the dashboard shows: statefulset for a pod of the
// StatefulSet, deploy otherwise.
func dashboardKind() string {
	if set, _ := setOfPod(os.Getenv("POD_NAME")); set != "" {
		return "statefulset"
	}
	return "deploy"
}

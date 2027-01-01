package app

import (
	"context"
	"errors"
	"os"
	"strconv"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"
)

// Downward API environment and labels of kwatch's replica pods.
const (
	// podIndexEnv is the pod's StatefulSet ordinal; empty before
	// Kubernetes 1.28, where the name's suffix says it.
	podIndexEnv = "KWATCH_POD_INDEX"
	// podRevisionEnv is the controller revision the pod runs.
	podRevisionEnv = "KWATCH_POD_REVISION"
	// instanceLabel names the installation on every kwatch pod of every
	// generation: StatefulSet, legacy Deployment and v2.0 standbys.
	instanceLabel = "app.kubernetes.io/instance"
	podIndexLabel = "apps.kubernetes.io/pod-index"
	revisionLabel = "controller-revision-hash"
	templateLabel = "pod-template-hash"
)

const (
	// peerCacheFor is how long the StatefulSet read stays good.
	peerCacheFor = 30 * time.Second
	// followersSeenFor is how long a standby seen connected counts
	// when the desired count cannot be read.
	followersSeenFor = 10 * time.Minute
	// peerReadTimeout bounds one API request about the peers.
	peerReadTimeout = 5 * time.Second
)

var (
	errNoClient   = errors.New("no Kubernetes client")
	errNoInstance = errors.New("the installation label is unknown")
)

// replicaTopology is where this pod sits among kwatch's replicas. It is
// read once per generation (resolveTopology, in own_workload.go) and
// does not change after.
type replicaTopology struct {
	// namespace is kwatch's own namespace.
	namespace string
	// pod is this pod's name (POD_NAME); "" outside a pod.
	pod string
	// set is the StatefulSet that owns this pod; "" for any other pod.
	set string
	// setUID is the UID of set from the pod's owner reference; "" when
	// the pod could not be read.
	setUID types.UID
	// deployment is the Deployment of a legacy pod; "" otherwise.
	deployment string
	// ordinal is this pod's index in set; -1 outside a StatefulSet.
	ordinal int
	// revision is the controller revision this pod runs; "" unknown.
	revision string
	// instance is the installation's instanceLabel; "" unknown.
	instance string
	// flagged is true when a v2 manifest says which pod is first
	// (KWATCH_STANDBY set): the pod then belongs to the Deployment plus
	// kwatch-standby layout, whose StatefulSet does not count the
	// primary.
	flagged bool
}

// first reports the pod that may take a Lease nobody ever held: the
// v2 manifests' KWATCH_STANDBY=false, else ordinal 0, else a Deployment
// pod without the flag.
func (t replicaTopology) first() bool {
	switch os.Getenv("KWATCH_STANDBY") {
	case "false":
		return true
	case "true":
		return false
	}
	if t.set != "" {
		return t.ordinal == 0
	}
	return true
}

// setPod reports a pod of this pod's StatefulSet: owned by its UID, or
// named like its ordinals when the UID is not known.
func (t replicaTopology) setPod(pod *corev1.Pod) bool {
	if t.set == "" {
		return false
	}
	owner := metav1.GetControllerOf(pod)
	if owner == nil || owner.Kind != "StatefulSet" {
		return false
	}
	if t.setUID != "" {
		return owner.UID == t.setUID
	}
	return owner.Name == t.set
}

// selector selects every kwatch pod of this installation; nil when the
// installation is not known.
func (t replicaTopology) selector() labels.Selector {
	if t.instance == "" {
		return nil
	}
	return labels.SelectorFromSet(labels.Set{instanceLabel: t.instance})
}

// replicaPeers says how many replicas kwatch should have beside this
// one and which other kwatch pods exist.
type replicaPeers struct {
	client kubernetes.Interface
	now    func() time.Time
	topo   replicaTopology
	// legacy is the count of a v2 manifest (KWATCH_STANDBYS); -1 unset.
	legacy int

	mu sync.Mutex
	// readAt is when the StatefulSet was last read, zero to read again.
	readAt time.Time
	// desired is its spec.replicas, -1 when the read failed.
	desired int
	// update is its status.updateRevision.
	update string
	// seen and seenAt are the most standbys connected at once and when
	// one last was, the count of last resort.
	seen   int
	seenAt time.Time
}

// newReplicaPeers counts the peers of topo with the injected clock.
func newReplicaPeers(
	client kubernetes.Interface, now func() time.Time, topo replicaTopology,
) *replicaPeers {
	legacy := -1
	if n, err := strconv.Atoi(os.Getenv("KWATCH_STANDBYS")); err == nil {
		legacy = max(n, 0)
	}
	return &replicaPeers{client: client, now: now, topo: topo,
		legacy: legacy, desired: -1}
}

// expected is how many standbys should run beside the leader: the
// StatefulSet's desired replicas less one, else KWATCH_STANDBYS, else
// the standbys seen in the last followersSeenFor. Reads are cached for
// peerCacheFor.
func (p *replicaPeers) expected(ctx context.Context) int {
	if p == nil {
		return 0
	}
	if desired, ok := p.desiredReplicas(ctx); ok {
		return max(desired-1, 0)
	}
	if p.legacy >= 0 {
		return p.legacy
	}
	return p.followersSeen()
}

// updateRevision is the StatefulSet's newest revision; "" unknown.
func (p *replicaPeers) updateRevision(ctx context.Context) string {
	if p == nil {
		return ""
	}
	p.desiredReplicas(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.update
}

// ownerUID is the UID of this pod's StatefulSet; "" when unknown.
func (p *replicaPeers) ownerUID() types.UID {
	if p == nil {
		return ""
	}
	return p.topo.setUID
}

// refresh makes the next expected read the StatefulSet again, before a
// stop or repair decision.
func (p *replicaPeers) refresh() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.readAt = time.Time{}
}

// outdated reports a pod on an older revision than its StatefulSet's.
func (p *replicaPeers) outdated(ctx context.Context) bool {
	if p == nil || p.topo.revision == "" {
		return false
	}
	update := p.updateRevision(ctx)
	return update != "" && update != p.topo.revision
}

// desiredReplicas reads the StatefulSet's replicas, or the cached ones.
func (p *replicaPeers) desiredReplicas(ctx context.Context) (int, bool) {
	if p.topo.set == "" || p.topo.flagged || p.client == nil {
		return 0, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.readAt.IsZero() && p.now().Sub(p.readAt) < peerCacheFor {
		return p.desired, p.desired >= 0
	}
	ctx, cancel := context.WithTimeout(ctx, peerReadTimeout)
	defer cancel()
	set, err := p.client.AppsV1().StatefulSets(p.topo.namespace).Get(ctx,
		p.topo.set, metav1.GetOptions{})
	p.readAt = p.now()
	if err != nil {
		klog.V(2).InfoS("the StatefulSet is unreadable; counting "+
			"standbys another way", "component", "replica",
			"reason", err.Error())
		p.desired = -1
		return 0, false
	}
	p.desired = 1
	if set.Spec.Replicas != nil {
		p.desired = int(*set.Spec.Replicas)
	}
	p.update = set.Status.UpdateRevision
	return p.desired, true
}

// seeFollowers records how many standbys are connected now.
func (p *replicaPeers) seeFollowers(n int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	if now.Sub(p.seenAt) > followersSeenFor {
		p.seen = 0
	}
	if n > 0 {
		p.seen, p.seenAt = max(p.seen, n), now
	}
}

func (p *replicaPeers) followersSeen() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.seenAt.IsZero() || p.now().Sub(p.seenAt) > followersSeenFor {
		return 0
	}
	return p.seen
}

// otherReplicaPods lists this installation's other kwatch pods of every
// generation that have not finished, terminating ones included.
func (p *replicaPeers) otherReplicaPods(
	ctx context.Context,
) ([]corev1.Pod, error) {
	if p == nil || p.client == nil {
		return nil, errNoClient
	}
	selector := p.topo.selector()
	if selector == nil {
		return nil, errNoInstance
	}
	ctx, cancel := context.WithTimeout(ctx, peerReadTimeout)
	defer cancel()
	list, err := p.client.CoreV1().Pods(p.topo.namespace).List(ctx,
		metav1.ListOptions{LabelSelector: selector.String()})
	if err != nil {
		return nil, err
	}
	var out []corev1.Pod
	for _, pod := range list.Items {
		if pod.Name == p.topo.pod || podFinished(&pod) {
			continue
		}
		out = append(out, pod)
	}
	return out, nil
}

// alone reports that no standby should run and no other kwatch pod
// exists, so nobody else can have a copy. Unknown is not alone.
func (p *replicaPeers) alone(ctx context.Context) bool {
	if p == nil || p.expected(ctx) != 0 {
		return false
	}
	others, err := p.otherReplicaPods(ctx)
	return err == nil && len(others) == 0
}

// nobodyToWaitFor reports that a stopping leader gains nothing by waiting
// for a standby: none should run, and either this pod stays in its
// StatefulSet and comes back on its own claim, or no other kwatch pod
// exists. A leader that is scaled away while another pod still copies has
// the only whole state. Other pods that cannot be listed do not hold up
// the stop.
func (p *replicaPeers) nobodyToWaitFor(ctx context.Context) bool {
	if p == nil {
		return true
	}
	if p.expected(ctx) != 0 {
		return false
	}
	desired, ok := p.desiredReplicas(ctx)
	if ok && p.topo.ordinal >= 0 && p.topo.ordinal < desired {
		return true
	}
	others, err := p.otherReplicaPods(ctx)
	return err != nil || len(others) == 0
}

func podFinished(pod *corev1.Pod) bool {
	return pod.Status.Phase == corev1.PodSucceeded ||
		pod.Status.Phase == corev1.PodFailed
}

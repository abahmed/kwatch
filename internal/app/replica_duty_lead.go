package app

import (
	"context"
	"sync/atomic"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/klog/v2"
)

// leaderDuty is what a leader keeps up besides the stream, once per
// dutyEvery: the role labels, the placement and the repairs.
type leaderDuty struct {
	topo   replicaTopology
	peers  *replicaPeers
	pods   corev1client.PodInterface
	health dutyHealth
	// holder names the Lease holder; ready reports a ready session.
	holder func() string
	ready  func() bool
	now    func() time.Time
	after  func(time.Duration) <-chan time.Time
	// roles and repairs are nil while switched off.
	roles   *roleWriter
	repairs *repairer
	zones   *zoneTracker
	where   *atomic.Pointer[placement]
	passes  *atomic.Int64
}

// dutiesApply reports a pod of a StatefulSet whose identity is known.
// A legacy Deployment pod and a v2 standby pod have none of the duties.
func dutiesApply(t replicaTopology) bool {
	return t.set != "" && !t.flagged && t.setUID != "" && t.pod != "" &&
		t.selector() != nil
}

// run makes a pass at once and then every dutyEvery until ctx ends.
func (l *leaderDuty) run(ctx context.Context) {
	defer l.end()
	for {
		l.pass(ctx)
		l.passes.Add(1)
		select {
		case <-ctx.Done():
			return
		case <-l.after(dutyEvery):
		}
	}
}

// end forgets what only a leader reports.
func (l *leaderDuty) end() {
	l.where.Store(nil)
	if l.health != nil {
		l.health.ClearComponentStatus(roleComponent)
		l.health.ClearComponentStatus(repairComponent)
	}
}

func (l *leaderDuty) pass(ctx context.Context) {
	pods, err := l.memberPods(ctx)
	if err != nil {
		klog.V(2).InfoS("could not list the replicas",
			"component", "replica", "operation", "duties", "err", err)
		return
	}
	// A pod the Lease no longer names writes no labels: they would
	// fight the new leader's.
	if l.roles != nil && l.holder() == l.topo.pod {
		l.roles.apply(ctx, pods)
	}
	desired, ok := l.peers.desiredReplicas(ctx)
	if !ok {
		return
	}
	where := l.zones.assess(ctx, l.now(), desired, pods)
	l.where.Store(&where)
	l.repair(ctx, pods)
}

// repair runs the repairs on a fresh desired count, while this pod
// holds the Lease with a ready session and a pod needs it.
func (l *leaderDuty) repair(ctx context.Context, pods []corev1.Pod) {
	rp := l.repairs
	if rp == nil || !l.ready() || l.holder() != l.topo.pod ||
		(rp.job == nil && !unsettled(pods, l.topo.pod)) {
		return
	}
	l.peers.refresh()
	desired, ok := l.peers.desiredReplicas(ctx)
	if !ok {
		return
	}
	rp.pass(ctx, repairScene{now: l.now(), set: l.topo.set,
		owner: l.topo.setUID, desired: desired, self: l.topo.pod,
		holder: l.holder()}, pods)
}

// unsettled reports a pod other than self that is Pending or stopping.
func unsettled(pods []corev1.Pod, self string) bool {
	for i := range pods {
		pod := &pods[i]
		if pod.Name != self && (pod.DeletionTimestamp != nil ||
			pod.Status.Phase == corev1.PodPending) {
			return true
		}
	}
	return false
}

// memberPods are the unfinished pods of this pod's StatefulSet.
func (l *leaderDuty) memberPods(ctx context.Context) ([]corev1.Pod, error) {
	ctx, cancel := context.WithTimeout(ctx, peerReadTimeout)
	defer cancel()
	list, err := l.pods.List(ctx,
		metav1.ListOptions{LabelSelector: l.topo.selector().String()})
	if err != nil {
		return nil, err
	}
	var out []corev1.Pod
	for i := range list.Items {
		pod := &list.Items[i]
		if l.topo.setPod(pod) && !podFinished(pod) {
			out = append(out, *pod)
		}
	}
	return out, nil
}

// leadDuties starts the leader's duties; they end with haltDuties or
// when ctx (the leader session) ends.
func (r *replicas) leadDuties(ctx context.Context, deps *serverDeps) {
	if r == nil || r.peers == nil || r.peers.client == nil ||
		!dutiesApply(r.topo) {
		return
	}
	duty := r.newLeaderDuty(deps, dutySettingsFromEnv())
	r.duties.start(ctx, "replica-duties", duty.run)
}

func (r *replicas) newLeaderDuty(
	deps *serverDeps, settings dutySettings,
) *leaderDuty {
	client, topo := r.peers.client, r.topo
	var health dutyHealth
	ready := func() bool { return false }
	if deps.healthServer != nil {
		health, ready = deps.healthServer, deps.healthServer.Ready
	}
	pods := client.CoreV1().Pods(topo.namespace)
	l := &leaderDuty{topo: topo, peers: r.peers, pods: pods,
		health: health, ready: ready, now: r.now, after: time.After,
		holder: r.leaseHolder,
		zones:  newZoneTracker(client.CoreV1().Nodes()),
		where:  &r.duties.where, passes: &r.duties.passes}
	if settings.roleLabel {
		l.roles = newRoleWriter(pods, topo.pod, topo.setPod, health)
	}
	if settings.repairs() {
		l.repairs = newRepairer(client, topo.namespace, settings, health)
	}
	return l
}

// leaseHolder is the pod the Lease names, "" when unknown.
func (r *replicas) leaseHolder() string {
	if r.watch == nil {
		return ""
	}
	return r.watch.current().holder
}

// followDuties relabels this pod standby when it still says leader.
func (r *replicas) followDuties(ctx context.Context, deps *serverDeps) {
	if r == nil || r.peers == nil || r.peers.client == nil ||
		!dutiesApply(r.topo) || !dutySettingsFromEnv().roleLabel {
		return
	}
	pods := r.peers.client.CoreV1().Pods(r.topo.namespace)
	var health dutyHealth
	if deps.healthServer != nil {
		health = deps.healthServer
	}
	self := r.topo.pod
	r.duties.start(ctx, "replica-stand-down", func(ctx context.Context) {
		if reason := standDown(ctx, pods, self, time.After); reason != "" {
			reportDuty(health, roleComponent, reason)
		}
	})
}

// haltDuties ends this pod's duties and waits for them.
func (r *replicas) haltDuties() {
	if r == nil {
		return
	}
	r.duties.halt()
}

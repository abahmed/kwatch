//go:build e2e

package scenarios

import (
	"sort"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// The leader repairs its own standbys: a standby whose disk is on a node
// it can no longer use gets a new disk, and a standby stuck terminating on
// a node that is down is force-deleted. Both wait for thresholds that
// scripts/test-kind-scenarios.sh shortens (see repairAfter).

const (
	// nodeEvictWait bounds how long Kubernetes takes to mark the Pods of
	// a NotReady node for deletion: the manifests tolerate it for 30
	// seconds, Kubernetes' own default is five minutes.
	nodeEvictWait = 5*time.Minute + slackTime
	// forceDeleteWait bounds the force delete once the Pod is marked: the
	// leader waits for its 150 second grace period to end, then for its
	// next 30 second round.
	forceDeleteWait = 150*time.Second + 30*time.Second + slackTime
)

// TestScenarioReplicaDiskReplacement strands a standby away from its disk:
// its node is cordoned and its Pod deleted, so the new Pod cannot go where
// the volume is. The leader replaces that claim, the standby starts on
// another node and copies the state again, and the leader keeps its own
// Lease and disk. The stranded standby is kwatch-2, an ordinal no other
// scenario repairs, because the leader waits a while before it repairs
// the same ordinal again.
func TestScenarioReplicaDiskReplacement(t *testing.T) {
	inNamespaceAlone(t, "lifecycle.replica-disk-replacement",
		func(s *Scenario) {
			s.ScaleKwatch(3)
			holder := s.LeaseHolder()
			leaderClaim := s.Claim(holder.Name)
			standby := s.KwatchPod(kwatchPodName(2))
			claim := s.Claim(standby.Name)
			s.CordonNode(standby.Spec.NodeName)
			s.DeleteKwatchPod(standby.Name)
			s.WaitForVolumeConflict(standby)

			s.ExpectClaimReplaced(claim, repairAfter+repairWait)
			s.WaitForKwatchReplicas(3)
			s.ExpectRepairCounted("disk_replaced")
			s.ExpectLeaderKept(holder)
			s.ExpectClaimKept(leaderClaim)
		})
}

// TestScenarioReplicaNodeLoss stops the node of a standby. Kubernetes
// marks the standby's Pod for deletion but cannot finish while the node is
// down; the leader force-deletes it and keeps the Lease, and the standby
// runs again once its node is back.
func TestScenarioReplicaNodeLoss(t *testing.T) {
	inNamespaceAlone(t, "lifecycle.replica-node-loss-force-delete",
		func(s *Scenario) {
			s.RequireKind()
			node := s.StartStandbyOnFreeNode()
			holder := s.LeaseHolder()
			standby := s.StandbyPod()
			s.StopNode(node)
			s.WaitForTerminating(standby, nodeEvictWait)

			s.ExpectPodReplaced(standby, forceDeleteWait)
			s.ExpectRepairCounted("pod_force_deleted")
			s.ExpectLeaderKept(holder)
			s.StartNode(node)
			s.WaitForKwatchReplicas(2)
		})
}

// StartStandbyOnFreeNode scales Kwatch to two replicas with the standby on
// a worker that runs neither the leader nor the receiver, so stopping that
// worker takes only the standby away. It returns that worker.
func (s *Scenario) StartStandbyOnFreeNode() string {
	s.T.Helper()
	var undo []func()
	for _, node := range s.nodesRunning(infraNamespaces) {
		undo = append(undo, s.CordonNode(node))
	}
	s.ScaleKwatch(2)
	for _, uncordon := range undo {
		uncordon()
	}
	node := s.StandbyPod().Spec.NodeName
	// Later node scenarios pick another worker (see FreeWorkerNode).
	disruptedMu.Lock()
	disruptedNodes[node] = true
	disruptedMu.Unlock()
	return node
}

// nodesRunning lists the nodes that run a Pod of the namespaces.
func (s *Scenario) nodesRunning(namespaces []string) []string {
	s.T.Helper()
	seen := map[string]bool{}
	for _, namespace := range namespaces {
		pods, err := s.Env.Client.CoreV1().Pods(namespace).List(
			s.Ctx, metav1.ListOptions{})
		s.Must(err)
		for _, pod := range pods.Items {
			if pod.Spec.NodeName != "" {
				seen[pod.Spec.NodeName] = true
			}
		}
	}
	nodes := make([]string, 0, len(seen))
	for node := range seen {
		nodes = append(nodes, node)
	}
	sort.Strings(nodes)
	return nodes
}

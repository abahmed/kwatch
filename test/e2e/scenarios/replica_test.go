//go:build e2e

package scenarios

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/test/e2e/harness"
)

// Kwatch runs as one StatefulSet: kwatch-0 alone by default, and standbys
// next to it when the replica count is raised. The Lease holder leads; the
// others copy its state and take over when it goes.

// TestScenarioReplicaSingle checks the default install: one replica with
// its own disk that holds the Lease, comes back under the same name with
// the same disk, and never asks for a standby it was not given.
func TestScenarioReplicaSingle(t *testing.T) {
	inNamespaceAlone(t, "lifecycle.replica-single", func(s *Scenario) {
		s.ExpectSingleReplicaInstall()
		s.ExpectRoleLabels()
		claim := s.Claim(kwatchPodName(0))

		oldHolder, newHolder := s.DeleteLeader()
		if newHolder.Name != kwatchPodName(0) ||
			newHolder.UID == oldHolder.UID {
			t.Fatalf("Lease went from %+v to %+v, want a new kwatch-0",
				oldHolder, newHolder)
		}
		s.ExpectKwatchHealthy()
		s.ExpectClaimKept(claim)
		s.ExpectRoleLabels()
		s.ExpectStandbys(0, 0)
		s.ExpectNoHealthReasonFor(reasonStandbyMissing, standbyMissingAfter)
	})
}

// TestScenarioReplicaFailover deletes the leader's Pod while a standby
// runs. The standby takes the Lease with the whole state: nothing told
// before is told again, and the role labels follow the Lease. A role label
// someone removes is reported and written again.
func TestScenarioReplicaFailover(t *testing.T) {
	inNamespaceAlone(t, "lifecycle.replica-failover", func(s *Scenario) {
		s.ScaleKwatch(2)
		s.ExpectRoleLabels()
		s.ClearReceiver()
		s.CreateDeployment("failover", "crash")
		s.ExpectIncident("failover", "CrashLoopBackOff", 0)
		sent := harness.DeliveryMatch{
			Name: "failover", Reason: "CrashLoopBackOff",
		}
		s.WaitForDeliveries(sent, 1)

		oldHolder, newHolder := s.DeleteLeaderForStandby()
		if newHolder.Name == oldHolder.Name {
			t.Fatalf("%s took the Lease back; the standby did not",
				newHolder.Name)
		}
		s.WaitForKwatchReplicas(2)
		s.ExpectRoleLabels()
		s.ExpectDeliveries(sent, 1)
		s.ExpectKwatchHealthy()

		s.RemoveRoleLabel(s.StandbyPod().Name)
		s.ExpectHealthReason(reasonRoleLabelRemoved, roleLabelWait)
		s.ExpectRoleLabels()
	})
}

// TestScenarioReplicaRollingHandover changes the Pod template while a
// leader and a standby run. The rollout replaces both Pods one at a time
// and the Lease moves to a new Pod without telling anything again or
// announcing Kwatch's own rollout.
func TestScenarioReplicaRollingHandover(t *testing.T) {
	inNamespaceAlone(t, "lifecycle.replica-rolling-handover",
		func(s *Scenario) {
			s.ScaleKwatch(2)
			s.ClearReceiver()
			s.CreateDeployment("rolling", "crash")
			s.ExpectIncident("rolling", "CrashLoopBackOff", 0)
			sent := harness.DeliveryMatch{
				Name: "rolling", Reason: "CrashLoopBackOff",
			}
			s.WaitForDeliveries(sent, 1)
			before := s.LeaseHolder()

			s.RollKwatch()
			if after := s.LeaseHolder(); after.UID == before.UID {
				t.Fatalf("the rollout left the Lease with %s", before.Name)
			}
			s.ExpectRoleLabels()
			s.ExpectDeliveries(sent, 1)
			s.ExpectNoKwatchIncident()
			s.ExpectKwatchHealthy()
		})
}

// TestScenarioReplicaScale scales from one replica to three and back. The
// new standbys get disks of their own and catch up; scaling down keeps
// their disks and the leader and asks for no standby.
func TestScenarioReplicaScale(t *testing.T) {
	inNamespaceAlone(t, "lifecycle.replica-scale", func(s *Scenario) {
		holder := s.LeaseHolder()
		s.ScaleKwatch(3)
		s.ExpectClaimsBound(3)
		s.ExpectRoleLabels()
		s.ExpectStandbys(2, 2)
		s.ExpectNoHealthReason(reasonStandbyMissing)

		first, second := s.Claim(kwatchPodName(1)), s.Claim(kwatchPodName(2))
		s.ScaleKwatch(1)
		s.ExpectClaimKept(first)
		s.ExpectClaimKept(second)
		s.ExpectLeaderKept(holder)
		s.ExpectStandbys(0, 0)
		s.ExpectNoHealthReasonFor(reasonStandbyMissing, standbyMissingAfter)
		s.ExpectNoKwatchIncident()
	})
}

// TestScenarioApplyKeepsReplicas applies the release manifest again while
// two replicas run. The manifest sets no replica count, so the scaled
// count and both Pods stay.
func TestScenarioApplyKeepsReplicas(t *testing.T) {
	inNamespaceAlone(t, "lifecycle.apply-keeps-replicas", func(s *Scenario) {
		manifest := s.RequireManifest()
		s.ScaleKwatch(2)
		before := podUIDs(s.KwatchPods())

		s.Kubectl("apply", "-f", manifest)
		s.WaitForKwatchReplicas(2)
		after := podUIDs(s.KwatchPods())
		for name, uid := range before {
			if after[name] != uid {
				t.Fatalf("applying the manifest replaced %s", name)
			}
		}
	})
}

// ExpectSingleReplicaInstall checks the shape of the default install: the
// StatefulSet asks for one replica, the headless Service serves the
// replica port, kwatch-0 holds the Lease and its claim is bound.
func (s *Scenario) ExpectSingleReplicaInstall() {
	s.T.Helper()
	set, err := s.Env.Client.AppsV1().StatefulSets(kwatchNamespace).Get(
		s.Ctx, kwatchStatefulSet, metav1.GetOptions{})
	s.Must(err)
	if set.Spec.Replicas != nil && *set.Spec.Replicas != 1 {
		s.T.Fatalf("StatefulSet asks for %d replicas", *set.Spec.Replicas)
	}
	if set.Spec.ServiceName != replicasService {
		s.T.Fatalf("StatefulSet service is %q", set.Spec.ServiceName)
	}
	service, err := s.Env.Client.CoreV1().Services(kwatchNamespace).Get(
		s.Ctx, replicasService, metav1.GetOptions{})
	s.Must(err)
	if service.Spec.ClusterIP != corev1.ClusterIPNone {
		s.T.Fatalf("%s is not headless", replicasService)
	}
	s.WaitForKwatchReplicas(1)
	if holder := s.LeaseHolder(); holder.Name != kwatchPodName(0) {
		s.T.Fatalf("Lease holder is %s, want %s",
			holder.Name, kwatchPodName(0))
	}
	s.ExpectClaimsBound(1)
}

// waitForKwatchAge waits until every Kwatch Pod has run for at least age.
func (s *Scenario) waitForKwatchAge(age time.Duration) {
	s.T.Helper()
	s.Must(s.Env.WaitForKwatchAge(s.Ctx, age))
}

// RequireManifest returns the candidate deploy.yaml the run installed, or
// skips the scenario when the run did not say where it is.
func (s *Scenario) RequireManifest() string {
	s.T.Helper()
	if s.Env.Config.Manifest == "" {
		s.T.Skip("KWATCH_MANIFEST is not set; " +
			"scripts/test-kind-scenarios.sh sets it")
	}
	return s.Env.Config.Manifest
}

// Kubectl runs one kubectl command as an operator would and stops the
// test when it fails.
func (s *Scenario) Kubectl(args ...string) []byte {
	s.T.Helper()
	output, err := s.Env.Kubectl(s.Ctx, args...)
	s.Must(err)
	return output
}

func podUIDs(pods []corev1.Pod) map[string]string {
	uids := make(map[string]string, len(pods))
	for _, pod := range pods {
		uids[pod.Name] = string(pod.UID)
	}
	return uids
}

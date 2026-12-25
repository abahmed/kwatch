//go:build e2e

package scenarios

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection/detectors"
)

// Both findings need five minutes of unavailability, which is longer than
// the incident waits, so the incident is announced for the pod's own
// failure, whose image is not on the node.
func TestScenarioStatefulSetFailure(t *testing.T) {
	inNamespace(t, "workload.statefulset", func(s *Scenario) {
		s.CreateStatefulSet(stuckStatefulSet("database"))
		s.ExpectIncident("database", "ErrImageNeverPull", 0)
	})
}

func TestScenarioDaemonSetFailure(t *testing.T) {
	inNamespace(t, "workload.daemonset", func(s *Scenario) {
		s.CreateDaemonSet(stuckDaemonSet("agent"))
		s.ExpectIncident("agent", "ErrImageNeverPull", 0)
	})
}

// A budget that cannot be met is raised only after ten minutes, counted
// from when Kwatch first sees it, so the scenario starts early. The
// budget's status only turns blocking after the pods exist and fail, so
// the wait adds one more slack time to the sustain.
//
// The budget joins the incident of the crashing Deployment, and a symptom
// that joins an announced incident is no news by itself. The rollout that
// fails a minute later is: its update names the budget too.
// The Deployment crashes from the start, so the first message says so. That
// its budget then blocks node drains follows from it: the finding joins the
// incident and sends no message of its own.
func TestScenarioPDBDisruption(t *testing.T) {
	inNamespaceEarly(t, "workload.pdb-disruption", func(s *Scenario) {
		s.CreateDeployment("protected", "crash",
			withFailingRollout(11*time.Minute))
		s.CreatePodDisruptionBudget(
			podDisruptionBudget("protected", "protected"))
		s.ExpectIncident("protected", "CrashLoopBackOff", 0)
		s.ExpectJoined("deployment", "protected", "poddisruptionbudget",
			"protected", "PdbViolation", 10*time.Minute)
	})
}

// The quota, not the ReplicaSet, is the root of the incident.
func TestScenarioReplicaSetFailure(t *testing.T) {
	inNamespace(t, "workload.replicaset", func(s *Scenario) {
		s.CreateResourceQuota(zeroPodQuota("zero-pods"))
		s.CreateReplicaSet(healthyReplicaSet("blocked"))
		s.ExpectIncident("zero-pods", "ReplicaSetFailure", 0)
	})
}

// An autoscaler whose Deployment does not exist can never scale anything.
// It is reported once the target has been missing for the condition grace.
func TestScenarioHPATargetMissing(t *testing.T) {
	inNamespace(t, "workload.hpa-target-missing", func(s *Scenario) {
		s.CreateAutoscaler(cpuAutoscaler("absent-target"))
		s.ExpectIncident("absent-target", "HPATargetMissing",
			detectors.DefaultConditionGrace)
	})
}

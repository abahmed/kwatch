package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
)

// ownedSteps are the commands for one finding of a container whose pod
// belongs to root.
func ownedSteps(
	root inventory.EntityID, pod string, f detection.Finding,
) []string {
	f.Entity = inventory.CoreID(kube.KindContainer, root.Namespace,
		pod+"/app")
	p := incident.Incident{Root: root}
	var out []string
	for _, step := range nextSteps(p, []detection.Finding{f}) {
		out = append(out, step.Command)
	}
	return out
}

// The grep keeps the header of each listing, whose first column is
// NAME for "get pods" and POD for "top pod --containers"; neither
// pattern has a word the reader must replace.
const pickServiceA = "kubectl get pods -n shop -o wide | " +
	"grep -E '^(NAME|service-a-)'"

// A controller's pod is replaced under a new name by a restart, a
// rollout or an eviction: a step that names it fails with NotFound
// minutes later. The steps read it through the controller instead.
func TestStepsReadAControllersPodThroughTheController(t *testing.T) {
	crash := detection.Finding{Reason: reasons.CrashLoopBackOff}
	for _, c := range []struct {
		name string
		root inventory.EntityID
		want string
	}{
		{"deployment",
			inventory.CoreID(kube.KindDeployment, "shop", "service-a"),
			"kubectl logs deploy/service-a -c app -n shop --previous"},
		{"daemonset", inventory.CoreID(kube.KindDaemonSet, "shop", "service-a"),
			"kubectl logs ds/service-a -c app -n shop --previous"},
		{"replicaset",
			inventory.CoreID(kube.KindReplicaSet, "shop", "service-a"),
			"kubectl logs rs/service-a -c app -n shop --previous"},
		{"job", inventory.CoreID(kube.KindJob, "shop", "service-a"),
			"kubectl logs job/service-a -c app -n shop --previous"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := ownedSteps(c.root, "service-a-7d9f-a", crash)

			assert.Equal(t, []string{c.want, pickServiceA}, got)
		})
	}
}

// kubectl reads one pod of a controller, the most available one, which
// may have no previous run: the next step says how to read another.
func TestPickPodStepNamesTheControllerRef(t *testing.T) {
	ref := podRefOf([]inventory.EntityID{
		inventory.CoreID(kube.KindDeployment, "shop", "service-a")},
		inventory.CoreID(kube.KindContainer, "shop", "service-a-7d9f-a/app"))

	steps := ref.pickPodStep()

	assert.Equal(t, []notification.Step{{
		Text: "kubectl reads only one of service-a's pods; to read another, " +
			"find it in this list and use its name in place of " +
			"deploy/service-a",
		Command: pickServiceA,
		Note:    true,
	}}, steps)
}

// A StatefulSet's pod keeps its name when replaced, a bare pod has no
// controller, and a CronJob cannot be read by kubectl logs: those keep
// the pod's own name.
func TestStepsKeepThePodNameWhenItIsStable(t *testing.T) {
	crash := detection.Finding{Reason: reasons.CrashLoopBackOff}
	for _, c := range []struct {
		name string
		root inventory.EntityID
		pod  string
	}{
		{"statefulset", inventory.CoreID(kube.KindStatefulSet, "shop",
			"db"), "db-0"},
		{"bare pod", inventory.CoreID(kube.KindPod, "shop", "service-a-7d9f-a"),
			"service-a-7d9f-a"},
		{"cronjob", inventory.CoreID(kube.KindCronJob, "shop", "service-a"),
			"service-a-29170-a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := ownedSteps(c.root, c.pod, crash)

			assert.Equal(t, []string{"kubectl logs " + c.pod +
				" -c app -n shop --previous"}, got)
		})
	}
}

// The longest controller name wins, as the pod is named after it.
func TestPodRefPicksTheLongestMatchingController(t *testing.T) {
	ref := podRefOf([]inventory.EntityID{
		inventory.CoreID(kube.KindDeployment, "shop", "service-a"),
		inventory.CoreID(kube.KindDeployment, "shop", "service-a-api"),
	}, inventory.CoreID(kube.KindContainer, "shop", "service-a-api-7d9f-a/app"))

	assert.Equal(t, "deploy/service-a-api -c app", ref.logs())
	assert.Equal(t, "pod service-a-api-7d9f-a", ref.describe())

	other := podRefOf([]inventory.EntityID{
		inventory.CoreID(kube.KindDeployment, "service-i", "service-a"),
	}, inventory.CoreID(kube.KindContainer, "shop", "service-a-7d9f-a/app"))
	assert.Equal(t, "service-a-7d9f-a -c app", other.logs())
}

// A pod is described by its own name: a prefix also matches a sibling
// named like the controller and reads as a cut name.
func TestStepsDescribeTheFailingPodByName(t *testing.T) {
	serviceA := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
	for _, c := range []struct {
		name    string
		finding detection.Finding
		want    []string
	}{
		{"never started", detection.Finding{
			Reason: reasons.CreateConfigError},
			[]string{"kubectl describe pod service-a-7d9f-a -n shop"}},
		{"never restarted", detection.Finding{
			Reason: reasons.ReadinessProbeFailed},
			[]string{"kubectl describe pod service-a-7d9f-a -n shop",
				"kubectl logs deploy/service-a -c app -n shop", pickServiceA,
				"kubectl describe deploy/service-a -n shop"}},
		{"liveness kill", detection.Finding{
			Reason: reasons.LivenessProbeFailed,
			Evidence: []detection.Evidence{{Label: "restarts",
				Value: "2"}}},
			[]string{"kubectl logs deploy/service-a -c app -n shop --previous",
				pickServiceA, "kubectl describe deploy/service-a -n shop"}},
		{"init container", detection.Finding{
			Reason: reasons.InitContainerWaiting},
			[]string{"kubectl logs deploy/service-a -c app -n shop",
				pickServiceA}},
		{"evicted", detection.Finding{Reason: reasons.Evicted},
			[]string{"kubectl describe pod service-a-7d9f-a -n shop"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want,
				ownedSteps(serviceA, "service-a-7d9f-a", c.finding))
		})
	}
}

func TestStepsCompareMemoryOfEveryPodOfTheController(t *testing.T) {
	serviceA := inventory.CoreID(kube.KindDeployment, "shop", "service-a")

	got := ownedSteps(serviceA, "service-a-7d9f-a",
		detection.Finding{Reason: reasons.OOMKilled,
			Evidence: []detection.Evidence{
				{Label: "last termination", Value: "OOMKilled"}}})

	assert.Equal(t, []string{
		"kubectl logs deploy/service-a -c app -n shop --previous", pickServiceA,
		"kubectl top pod -n shop --containers | " +
			"grep -E '^(POD|service-a-)'",
	}, got)
}

// A controller found in the impact, not the root, is used too.
func TestStepsFindTheControllerInTheImpact(t *testing.T) {
	serviceA := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
	ct := inventory.CoreID(kube.KindContainer, "shop", "service-a-7d9f-a/app")
	p := incident.Incident{
		Root:   inventory.CoreID(kube.KindConfigMap, "shop", "conf"),
		Impact: []inventory.EntityID{serviceA},
	}

	steps := symptomSteps(knownOwners(p), []detection.Finding{{Entity: ct,
		Reason: reasons.CrashLoopBackOff}})

	assert.Equal(t, "kubectl logs deploy/service-a -c app -n shop --previous",
		steps[0].Command)
}

func TestNewPodCommandsMapToThePodStateCheck(t *testing.T) {
	assert.Equal(t, incident.CheckPodState, stepCheck(pickServiceA))
	assert.Equal(t, incident.CheckPodState,
		stepCheck("kubectl describe pod service-a-7d9f-a -n shop"))
	assert.Equal(t, incident.CheckUsage,
		stepCheck("kubectl top pod -n shop --containers"))
}

// A pending pod of a controller is described by its own name.
func TestStepsDescribeAPendingPodByName(t *testing.T) {
	serviceA := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
	pod := inventory.CoreID(kube.KindPod, "shop", "service-a-7d9f-a")

	steps := nextSteps(incident.Incident{Root: serviceA},
		[]detection.Finding{{Entity: pod, Reason: "Unschedulable"}})

	assert.Equal(t, []notification.Step{{
		Text:    "See the pod's state and events",
		Command: "kubectl describe pod service-a-7d9f-a -n shop",
	}}, steps)
}

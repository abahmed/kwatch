package investigate

import (
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var panicLines = []string{"starting api", "panic: runtime error: " +
	"invalid memory address or nil pointer dereference"}

// replicasCrashing is a Deployment whose replicas, named after pods,
// all crash on two nodes, and the incident of the Deployment with them
// as members.
func replicasCrashing(
	t *testing.T, pods ...string,
) (*inventory.Model, incident.Incident) {
	t.Helper()
	dep := inventory.CoreID(kube.KindDeployment, "shop", "api")
	rs := inventory.CoreID(kube.KindReplicaSet, "shop", "api-7f")
	obs := []inventory.Observation{observed(dep, nil), observed(rs, nil),
		related(rs, inventory.OwnedBy, dep)}
	p := incidentOf(dep)
	for i, name := range pods {
		pod := inventory.CoreID(kube.KindPod, "shop", name)
		c := inventory.CoreID(kube.KindContainer, "shop", name+"/app")
		node := inventory.CoreID(kube.KindNode, "",
			[]string{"node-a", "node-b"}[i%2])
		obs = append(obs, observed(node, nil),
			observed(pod, map[string]inventory.Value{
				kube.AttrPhase: text("Running")}),
			related(pod, inventory.OwnedBy, rs),
			related(pod, inventory.RunsOn, node),
			observed(c, map[string]inventory.Value{
				kube.AttrRestarts:     num(5),
				kube.AttrLastReason:   text("Error"),
				kube.AttrLastExitCode: num(2),
				kube.AttrStateReason:  text("CrashLoopBackOff")}),
			related(c, inventory.PartOf, pod))
		f := finding(c, "CrashLoop")
		p.Members[f.Key()] = f
	}
	return testModel(t, obs...), p
}

func spreadFact(r Result) string {
	if r.Correlation == nil {
		return ""
	}
	for _, f := range r.Correlation.Facts {
		if f.Label == incident.CorrelationSpread {
			return f.Value
		}
	}
	return ""
}

// Three replicas crash with the same panic. Their logs are shown once,
// and the spread still counts all three (before: "Only this pod").
func TestSpreadCountsReplicasWhoseLogsWereShownOnce(t *testing.T) {
	model, p := replicasCrashing(t, "api-7f-a", "api-7f-b", "api-7f-c")
	_, r := planAndRun(t, Sources{Model: model,
		Tail: tailOf(panicLines, nil)}, p)
	if n := len(sectionsOf(r, incident.CheckLogs)); n != 2 {
		t.Errorf("%d log sections, want one pod's two runs", n)
	}
	want := "Same output in 3 of 3 pods, on 2 nodes"
	if got := spreadFact(r); got != want {
		t.Fatalf("spread = %q, want %q", got, want)
	}
}

// A signature read from the crash alone, with no log of any pod, says
// nothing about how far it reaches (before: "Only this pod").
func TestSpreadSaysNothingWithoutLogs(t *testing.T) {
	model, p := replicasCrashing(t, "api-7f-a", "api-7f-b")
	report := []incident.Section{{Check: incident.CheckCrash,
		Subject: "api-7f-a/app", Lines: panicLines[1:]}}
	sig := failureSignature(model, p, report)
	if sig.class == "" {
		t.Fatal("no signature")
	}
	if got := spreadOf(model, p, report, sig); got != "" {
		t.Fatalf("spread = %q, want none", got)
	}
}

// One pod whose logs carry the signature, of two read, is only that pod.
func TestSpreadNamesOnlyThisPodWhenOthersDiffer(t *testing.T) {
	model, p := replicasCrashing(t, "api-7f-a", "api-7f-b")
	report := []incident.Section{
		{Check: incident.CheckLogs, Subject: "api-7f-a/app",
			Lines: panicLines},
		{Check: incident.CheckLogs, Subject: "api-7f-b/app",
			Lines: []string{"starting api", "listening on :8080"}},
	}
	sig := failureSignature(model, p, report)
	if got := spreadOf(model, p, report, sig); got != "Only this pod" {
		t.Fatalf("spread = %q, want only this pod", got)
	}
}

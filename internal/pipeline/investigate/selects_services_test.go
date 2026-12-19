package investigate

import (
	"context"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// selectedModel is the crash model with Service web selecting the
// crashing pod by its label, and Service lonely selecting no pod.
func selectedModel(t *testing.T) (*inventory.Model, inventory.EntityID) {
	t.Helper()
	web := inventory.CoreID(kube.KindService, "shop", "web")
	lonely := inventory.CoreID(kube.KindService, "shop", "lonely")
	return testModel(t,
		observed(crashPod, map[string]inventory.Value{
			kube.AttrPhase:  text("Running"),
			kube.AttrLabels: text("app=web")}),
		observed(crashContainer, map[string]inventory.Value{
			kube.AttrStateReason: text("CrashLoopBackOff")}),
		related(crashContainer, inventory.PartOf, crashPod),
		observed(web, map[string]inventory.Value{
			kube.AttrSelector: text("app=web")}),
		observed(lonely, map[string]inventory.Value{
			kube.AttrSelector: text("app=nobody")}),
	), web
}

// The Services in front of the failing pods are read from the selector:
// no Selects edge is ever stored.
func TestServicesOfReadsTheServicesSelectingTheFailingPods(t *testing.T) {
	model, web := selectedModel(t)

	got := servicesOf(model, crashIncident())

	if len(got) != 1 || got[0] != web {
		t.Fatalf("services in front of the pod = %v, want [%v]", got, web)
	}
}

func TestServiceSectionCountsTheSelectedPods(t *testing.T) {
	model, web := selectedModel(t)

	sec := serviceSection(context.Background(), Sources{Model: model}, web)

	if !hasFact(sec.Facts, "Selected pods", "1") {
		t.Fatalf("facts = %+v, want one selected pod", sec.Facts)
	}
}

func TestDescribeTargetAndConfirmNoPodsCountTheSelectedPods(t *testing.T) {
	model, web := selectedModel(t)
	lonely := inventory.CoreID(kube.KindService, "shop", "lonely")

	if got := describeTarget(model, web); !strings.Contains(got,
		"selects 1 pods") {
		t.Errorf("describeTarget(web) = %q, want 1 pod", got)
	}
	if got := describeTarget(model, lonely); !strings.Contains(got,
		"selects 0 pods") {
		t.Errorf("describeTarget(lonely) = %q, want 0 pods", got)
	}
	p := crashIncident()
	p.Root = web
	if got := confirmNoPods(model, p, nil, signature{}); got != "" {
		t.Errorf("web selects a pod, yet confirmNoPods = %q", got)
	}
	p.Root = lonely
	if got := confirmNoPods(model, p, nil, signature{}); got == "" {
		t.Error("lonely selects no pod, yet confirmNoPods is empty")
	}
}

func hasFact(facts []incident.SectionFact, label, value string) bool {
	for _, f := range facts {
		if f.Label == label && f.Value == value {
			return true
		}
	}
	return false
}

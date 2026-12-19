package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// selectsModel has Service api selecting two of three pods, a Service
// with no selector, and a pod of another namespace with the same label.
func selectsModel(t *testing.T) *inventory.Model {
	t.Helper()
	model := inventory.NewModel(inventory.Options{})
	observe := func(id inventory.EntityID, attrs map[string]inventory.Value) {
		_, err := model.Apply(inventory.Observation{
			Kind: inventory.Observed, Source: kube.ObservationSource,
			At: fixedTime(), Entity: id, Attributes: attrs})
		if err != nil {
			t.Fatal(err)
		}
	}
	ns := testNamespace
	labels := func(text string) map[string]inventory.Value {
		return map[string]inventory.Value{
			kube.AttrLabels: inventory.Text(text)}
	}
	observe(inventory.CoreID(kube.KindPod, ns, "a"), labels("app=api"))
	observe(inventory.CoreID(kube.KindPod, ns, "b"), labels("app=api,x=y"))
	observe(inventory.CoreID(kube.KindPod, ns, "c"), labels("app=other"))
	observe(inventory.CoreID(kube.KindPod, "elsewhere", "d"),
		labels("app=api"))
	observe(inventory.CoreID(kube.KindService, ns, "api"),
		map[string]inventory.Value{
			kube.AttrSelector: inventory.Text("app=api")})
	observe(inventory.CoreID(kube.KindService, ns, "headless"),
		map[string]inventory.Value{kube.AttrSelector: inventory.Text("")})
	return model
}

// Selects is never stored as an edge, so only the selector answers.
func TestSelectedPodsOfReadsTheSelectorNotTheEdges(t *testing.T) {
	model := selectsModel(t)
	svc := inventory.CoreID(kube.KindService, testNamespace, "api")

	assert.Empty(t, model.Related(svc, inventory.Selects,
		inventory.Outgoing))
	assert.Equal(t, []inventory.EntityID{
		inventory.CoreID(kube.KindPod, testNamespace, "a"),
		inventory.CoreID(kube.KindPod, testNamespace, "b")},
		kube.SelectedPodsOf(model, svc))
	assert.Empty(t, kube.SelectedPodsOf(model, inventory.CoreID(
		kube.KindService, testNamespace, "headless")))
	assert.Empty(t, kube.SelectedPodsOf(model, inventory.CoreID(
		kube.KindPod, testNamespace, "a")))
}

func TestSelectingServicesIsTheReverseOfSelectedPods(t *testing.T) {
	model := selectsModel(t)
	svc := inventory.CoreID(kube.KindService, testNamespace, "api")

	for _, pod := range model.Entities(kube.KindPod) {
		want := []inventory.EntityID(nil)
		for _, s := range model.Entities(kube.KindService) {
			for _, p := range kube.SelectedPodsOf(model, s) {
				if p == pod {
					want = append(want, s)
				}
			}
		}
		assert.Equal(t, want, kube.SelectingServices(model, pod),
			pod.String())
	}
	assert.Equal(t, []inventory.EntityID{svc}, kube.SelectingServices(
		model, inventory.CoreID(kube.KindPod, testNamespace, "a")))
	assert.Empty(t, kube.SelectingServices(model,
		inventory.CoreID(kube.KindPod, "elsewhere", "d")))
}

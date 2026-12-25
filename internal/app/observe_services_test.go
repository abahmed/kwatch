package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestObserveServicesCarryTheSelector(t *testing.T) {
	svc := &corev1.Service{Spec: corev1.ServiceSpec{
		Selector: map[string]string{"app": "prometheus"},
		Ports:    []corev1.ServicePort{{Port: 9090}}}}
	svc.Name, svc.Namespace = "p", "obs"
	d, ok := kube.ServiceSchema{}.Describe(svc)
	assert.True(t, ok)
	model := inventory.NewModel(inventory.Options{})
	_, err := model.Apply(inventory.Observation{Kind: inventory.Observed,
		Entity: d.ID, Attributes: d.Attributes, Source: "test"})
	assert.NoError(t, err)

	got := observeServices(model)

	assert.Len(t, got, 1)
	assert.Equal(t, "app=prometheus", got[0].Selector)
	assert.Equal(t, []int{9090}, got[0].Ports)
}

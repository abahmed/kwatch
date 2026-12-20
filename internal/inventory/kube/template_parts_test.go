package kube_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestTemplatePartsListsContainersAndVolumes(t *testing.T) {
	template := &corev1.PodTemplateSpec{Spec: corev1.PodSpec{
		InitContainers: []corev1.Container{{Name: "setup"}},
		Containers:     []corev1.Container{{Name: "app"}},
		Volumes:        []corev1.Volume{{Name: "data"}},
	}}

	assert.Equal(t, []string{"container/app", "container/setup",
		"volume/data"}, kube.TemplateParts(template))
}

// A list cut short would make the parts it dropped look added, so a
// template past the bound lists nothing.
func TestTemplatePartsDropsAnOversizedTemplate(t *testing.T) {
	template := &corev1.PodTemplateSpec{}
	for i := 0; i < 65; i++ {
		template.Spec.Volumes = append(template.Spec.Volumes,
			corev1.Volume{Name: fmt.Sprintf("v%d", i)})
	}

	assert.Nil(t, kube.TemplateParts(template))
}

package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

func annotatedTemplate(annotations map[string]string) *corev1.PodTemplateSpec {
	return &corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Annotations: annotations},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{
			Name: "app", Image: "app:1"}}},
	}
}

// A template annotation that only restarts the pods says so in the change,
// and a Reloader restart names the object that triggered it.
func TestTemplateDiffNamesWhatRestartedThePods(t *testing.T) {
	tests := []struct {
		name  string
		after map[string]string
		want  []inventory.FieldChange
	}{
		{"kubectl rollout restart", map[string]string{
			restartedAtAnnotation: "2026-12-01T10:00:00Z"},
			[]inventory.FieldChange{{Path: "template.restartedAt",
				After: "2026-12-01T10:00:00Z"}}},
		{"reloader, configmap", map[string]string{reloaderAnnotation: `{` +
			`"type":"CONFIGMAP","name":"app-config","namespace":"shop",` +
			`"hash":"abc","containerRefs":["app"],"observedAt":1}`},
			[]inventory.FieldChange{{Path: "template.reloadedFrom",
				After: "configmap app-config"}}},
		{"reloader, value that is not its json", map[string]string{
			reloaderAnnotation: "by hand"},
			[]inventory.FieldChange{{Path: "template.reloadedFrom",
				After: "by hand"}}},
		// Negative cases: nothing is read from other annotations.
		{"unrelated annotation", map[string]string{"team": "shop"},
			[]inventory.FieldChange{{Path: "spec.template",
				Before: TemplateHash(annotatedTemplate(nil)),
				After: TemplateHash(annotatedTemplate(
					map[string]string{"team": "shop"}))}}},
		{"reloader with another prefix", map[string]string{
			"reloader.example.com/last-reloaded-from": "{}"},
			[]inventory.FieldChange{{Path: "spec.template",
				Before: TemplateHash(annotatedTemplate(nil)),
				After: TemplateHash(annotatedTemplate(map[string]string{
					"reloader.example.com/last-reloaded-from": "{}"}))}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := templateDiff(annotatedTemplate(nil),
				annotatedTemplate(tt.after))
			assert.Equal(t, tt.want, got)
		})
	}
}

package observe

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPickScheme(t *testing.T) {
	tests := []struct {
		name     string
		names    []string
		override LabelScheme
		want     LabelScheme
		ok       bool
	}{
		{"classic", []string{"app", "namespace", "pod", "container"},
			LabelScheme{}, labelSchemes[0], true},
		{"otel", []string{"k8s_namespace_name", "k8s_pod_name"},
			LabelScheme{}, LabelScheme{Namespace: "k8s_namespace_name",
				Pod: "k8s_pod_name"}, true},
		{"unknown labels", []string{"job", "host"}, LabelScheme{},
			LabelScheme{}, false},
		{"override wins", []string{"namespace", "pod"},
			LabelScheme{Namespace: "ns", Pod: "p"},
			LabelScheme{Namespace: "ns", Pod: "p"}, true},
		{"half an override is ignored", []string{"namespace", "pod"},
			LabelScheme{Namespace: "ns"},
			LabelScheme{Namespace: "namespace", Pod: "pod"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := PickScheme(tt.names, tt.override)
			assert.Equal(t, tt.ok, ok)
			if ok && tt.want.Container != "" {
				assert.Equal(t, tt.want, got)
			}
			if ok {
				assert.Equal(t, tt.want.Namespace, got.Namespace)
				assert.Equal(t, tt.want.Pod, got.Pod)
			}
		})
	}
}

func TestSelectorQuotesValues(t *testing.T) {
	s := labelSchemes[0]
	assert.Equal(t, `{namespace="shop",pod="api-1",container="app"}`,
		s.Selector("shop", "api-1", "app"))
	assert.Equal(t, `{namespace="shop",pod="api-1"}`,
		s.Selector("shop", "api-1", ""))
	// A value cannot close the selector or add a matcher.
	got := s.Selector(`a"} or {x="`, "p", "")
	assert.Equal(t, `{namespace="a\"} or {x=\"",pod="p"}`, got)
}

package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// podRulesModel holds namespace shop labelled team=shop and a mutating
// configuration whose pod rules are lines.
func podRulesModel(
	t *testing.T, lines string,
) (*inventory.Model, inventory.Entity) {
	t.Helper()
	m := inventory.NewModel(inventory.Options{})
	config := inventory.CoreID(kube.KindMutatingWebhook, "", "injector")
	for id, attrs := range map[inventory.EntityID]map[string]inventory.Value{
		inventory.CoreID(kube.KindNamespace, "", "shop"): {
			kube.AttrLabels: inventory.Text("team=shop")},
		config: {kube.AttrWebhookPodRules: inventory.Text(lines)},
	} {
		_, err := m.Apply(inventory.Observation{Kind: inventory.Observed,
			Source: kube.ObservationSource, At: fixedTime(), Entity: id,
			Attributes: attrs})
		require.NoError(t, err)
	}
	e, ok := m.Entity(config)
	require.True(t, ok)
	return m, e
}

func TestPodWebhooksAppliesSelectors(t *testing.T) {
	tests := []struct {
		name, lines string
		want        []string
		known       bool
	}{
		{"no selectors", "a.example.com||", []string{"a.example.com"}, true},
		{"object opt-out", "a.example.com||inject notin (false)",
			nil, true},
		{"other namespace", "a.example.com|team=other|", nil, true},
		{"bad selector", "a.example.com|team in (|", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, config := podRulesModel(t, tt.lines)
			got, known := kube.PodWebhooks(m, config, "shop",
				labels.Set{"app": "api", "inject": "false"})
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.known, known)
		})
	}
}

// A mutating webhook that changes pods is listed whatever its failure
// policy; one that only sees other resources is not.
func TestMutatingSchemaListsPodRulesOfEveryPolicy(t *testing.T) {
	ignore := admissionv1.Ignore
	podRule := admissionv1.RuleWithOperations{
		Operations: []admissionv1.OperationType{admissionv1.Create},
		Rule: admissionv1.Rule{APIGroups: []string{""},
			Resources: []string{"pods"}}}
	other := admissionv1.RuleWithOperations{
		Operations: []admissionv1.OperationType{admissionv1.Create},
		Rule: admissionv1.Rule{APIGroups: []string{"apps"},
			Resources: []string{"deployments"}}}
	config := &admissionv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: "injector"},
		Webhooks: []admissionv1.MutatingWebhook{
			{Name: "a.example.com", FailurePolicy: &ignore,
				Rules: []admissionv1.RuleWithOperations{podRule},
				ObjectSelector: &metav1.LabelSelector{
					MatchLabels: map[string]string{"inject": "true"}}},
			{Name: "b.example.com",
				Rules: []admissionv1.RuleWithOperations{other}},
		},
	}

	d, ok := kube.WebhookSchema{Mutating: true}.Describe(config)
	require.True(t, ok)
	assert.Equal(t, "a.example.com||inject=true",
		text(d, kube.AttrWebhookPodRules))
}

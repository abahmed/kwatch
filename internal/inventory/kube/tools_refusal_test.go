package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

func refusalModel(t *testing.T, ids ...inventory.EntityID) inventory.Reader {
	t.Helper()
	model := inventory.NewModel(inventory.Options{})
	for _, id := range ids {
		_, err := model.Apply(inventory.Observation{Source: "test",
			Kind: inventory.Observed, Entity: id,
			Attributes: map[string]inventory.Value{}})
		assert.NoError(t, err)
	}
	return model
}

func TestDeniedPoliciesNamesTheObjectTheErrorQuotes(t *testing.T) {
	cluster := inventory.NewEntityID("kyverno.io", "clusterpolicy", "",
		"require-team")
	shop := inventory.NewEntityID("kyverno.io", "policy", "shop",
		"require-team")
	elsewhere := inventory.NewEntityID("kyverno.io", "policy", "other",
		"require-team")
	cel := inventory.NewEntityID("policies.kyverno.io", "validatingpolicy",
		"", "no-latest")
	template := inventory.NewEntityID("templates.gatekeeper.sh",
		"constrainttemplate", "", "k8srequiredlabels")
	constraint := inventory.NewEntityID("constraints.gatekeeper.sh",
		"k8srequiredlabels", "", "require-team")
	model := refusalModel(t, cluster, shop, elsewhere, cel, template,
		constraint)

	legacy := `admission webhook "validate.kyverno.svc-fail" denied the ` +
		"request: \n\nresource Deployment/shop/api was blocked due to " +
		"the following policies \n\nrequire-team:\n  check: 'failed'\n"
	tests := []struct {
		name string
		text string
		want []inventory.EntityID
	}{
		{"policy, cluster and namespace", legacy,
			[]inventory.EntityID{cluster, shop}},
		{"policy, text on one line", `admission webhook ` +
			`"validate.kyverno.svc-fail" denied the request: resource ` +
			`Deployment/shop/api was blocked due to the following ` +
			`policies require-team: check: failed`,
			[]inventory.EntityID{cluster, shop}},
		{"cel policy", `admission webhook "vpol.validate.kyverno.svc-` +
			`fail" denied the request: Policy no-latest failed: no`,
			[]inventory.EntityID{cel}},
		{"constraint", `admission webhook "validation.gatekeeper.sh" ` +
			`denied the request: [require-team] label team missing`,
			[]inventory.EntityID{constraint}},
		{"another policy", `admission webhook "validate.kyverno.svc-fail" ` +
			"denied the request: \n\nresource Deployment/shop/api was " +
			"blocked due to the following policies \n\nother:\n  r: m\n",
			nil},
		{"no tool webhook", "forbidden: require-team:\n  check: no", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ElementsMatch(t, tt.want,
				DeniedPolicies(model, tt.text, "shop"))
		})
	}
}

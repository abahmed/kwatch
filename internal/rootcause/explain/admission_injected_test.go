package explain

import (
	"slices"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// otherMutator adds a second mutating webhook configuration, called for
// pods with the given object selector, next to injectedCase's injector.
func otherMutator(f *fixture, name, rules string) {
	f.observe(inventory.CoreID(kube.KindMutatingWebhook, "", name),
		map[string]inventory.Value{
			kube.AttrFailurePolicy:   inventory.Text("Ignore"),
			kube.AttrWebhookNames:    inventory.Text("label.example.com"),
			kube.AttrWebhookPodRules: inventory.Text(rules),
		})
}

// With two configurations called for the refused pods, nothing tells
// which one added the part: neither is blamed, whatever their names
// sort to, and the namespace's own level stays the cause.
func TestInjectedRefusalNeedsTheOnlyMutator(t *testing.T) {
	for _, name := range []string{"aaa-label-mutator", "zzz-label-mutator"} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			effect := injectedCase(f, "volume/data", "")
			otherMutator(f, name, "label.example.com||")
			e := f.explain()
			c, ok := e.CauseOf(effect)
			if !ok || c.Row != "pod-security-rejects" {
				t.Fatalf("cause = %+v, want pod-security-rejects", c)
			}
			rival := inventory.CoreID(kube.KindMutatingWebhook, "", name)
			if !slices.Contains(areaOf(t, e, effect).Inputs, rival) {
				t.Fatalf("%s is not an input of the refusal", rival)
			}
		})
	}
}

// areaOf is the area of e that holds failure.
func areaOf(t *testing.T, e Explanation, failure inventory.EntityID) Area {
	t.Helper()
	for _, a := range e.Areas {
		if slices.Contains(a.Failures, failure) {
			return a
		}
	}
	t.Fatalf("no area holds %s", failure)
	return Area{}
}

// A second configuration whose selector skips the pods, or that calls
// no webhook for pods, leaves the injector as the only one that changed
// them; one whose selector cannot be judged may have changed them too.
func TestInjectedRefusalIgnoresMutatorsNotCalled(t *testing.T) {
	cases := map[string]struct {
		rules string
		want  string
	}{
		"selector skips the pods": {"label.example.com||team=other",
			RuleWebhookInjectsRefused},
		"no pod rules": {"", RuleWebhookInjectsRefused},
		"selector cannot be judged": {"label.example.com||((",
			"pod-security-rejects"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			effect := injectedCase(f, "volume/data", "")
			if tc.rules == "" {
				f.add(inventory.CoreID(kube.KindMutatingWebhook, "",
					"aaa-label-mutator"))
			} else {
				otherMutator(f, "aaa-label-mutator", tc.rules)
			}
			c, ok := f.explain().CauseOf(effect)
			if !ok || c.Row != tc.want {
				t.Fatalf("cause = %+v, want %s", c, tc.want)
			}
		})
	}
}

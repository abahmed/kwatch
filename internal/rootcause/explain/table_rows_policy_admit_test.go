package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	podSecurityText = "Error creating: pods \"api-1-x\" is forbidden: " +
		"violates PodSecurity \"restricted:latest\": " +
		"allowPrivilegeEscalation != false"
	limitRangeText = "Error creating: pods \"api-1-x\" is forbidden: " +
		"maximum cpu usage per Container is 1, but limit is 2"
	injectedText = "Error creating: pods \"api-1-x\" is forbidden: " +
		"violates PodSecurity \"restricted:latest\": restricted " +
		"volume types (volume \"agent-socket\" uses restricted volume " +
		"type \"hostPath\")"
	policyText = "Error creating: pods \"api-1-x\" is forbidden: " +
		"ValidatingAdmissionPolicy 'no-latest.example.com' with " +
		"binding 'no-latest-binding' denied request: image tag latest"
)

func labelledNamespace(f *fixture, labels string) inventory.EntityID {
	ns := inventory.CoreID(kube.KindNamespace, "", "shop")
	f.observe(ns, map[string]inventory.Value{
		kube.AttrLabels: inventory.Text(labels)})
	return ns
}

var policyAdmitRowCases = []rowCase{
	{row: "pod-security-rejects", want: "namespace//shop",
		build: func(f *fixture) inventory.EntityID {
			labelledNamespace(f, "pod-security.kubernetes.io/enforce="+
				"restricted")
			return createCase(f, podSecurityText)
		}},
	{row: RuleWebhookInjectsRefused,
		want: "mutatingwebhookconfiguration//agent-injector",
		build: func(f *fixture) inventory.EntityID {
			return injectedCase(f, "volume/data", "")
		}},
	{row: "limit-range-rejects", want: "limitrange/shop/bounds",
		build: func(f *fixture) inventory.EntityID {
			lr := inventory.CoreID(kube.KindLimitRange, "shop", "bounds")
			f.add(lr)
			f.relate(lr, inventory.Constrains,
				inventory.CoreID(kube.KindNamespace, "", "shop"))
			return createCase(f, limitRangeText)
		}},
	{row: "admission-policy-denies",
		want: "validatingadmissionpolicy//no-latest.example.com",
		build: func(f *fixture) inventory.EntityID {
			f.add(inventory.CoreID(kindAdmissionPolicy, "",
				"no-latest.example.com"))
			return createCase(f, policyText)
		}},
}

// A check is blamed only when the error quotes it: a namespace without
// an enforce label, a policy the error does not name and an unrelated
// refusal blame nothing.
func TestPolicyAdmissionNeedsTheErrorToQuoteIt(t *testing.T) {
	cases := map[string]func(*fixture) inventory.EntityID{
		"no enforce label": func(f *fixture) inventory.EntityID {
			labelledNamespace(f, "team=shop")
			return createCase(f, podSecurityText)
		},
		"another policy": func(f *fixture) inventory.EntityID {
			f.add(inventory.CoreID(kindAdmissionPolicy, "", "other"))
			return createCase(f, policyText)
		},
		"limit range with another error": func(f *fixture) inventory.EntityID {
			lr := inventory.CoreID(kube.KindLimitRange, "shop", "bounds")
			f.add(lr)
			f.relate(lr, inventory.Constrains,
				inventory.CoreID(kube.KindNamespace, "", "shop"))
			return createCase(f, "forbidden: exceeded quota: compute")
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			effect := build(f)
			if c, ok := f.explain().CauseOf(effect); ok &&
				c.Row != "" && isPolicyAdmitRow(c.Row) {
				t.Fatalf("row %s blamed %s", c.Row, c.Root)
			}
		})
	}
}

func isPolicyAdmitRow(name string) bool {
	for _, row := range policyAdmitRows {
		if row.Name == name {
			return true
		}
	}
	return false
}

// injectedCase is a restricted namespace whose Pod Security level
// refuses the pods of two workloads for the volume "agent-socket", next
// to an injector webhook with the given object selector. parts are the
// parts the workloads' templates declare.
func injectedCase(f *fixture, parts, objSel string) inventory.EntityID {
	labelledNamespace(f, "pod-security.kubernetes.io/enforce=restricted")
	f.observe(inventory.CoreID(kube.KindMutatingWebhook, "",
		"agent-injector"), map[string]inventory.Value{
		kube.AttrFailurePolicy: inventory.Text("Ignore"),
		kube.AttrWebhookNames:  inventory.Text("inject.example.com"),
		kube.AttrWebhookPodRules: inventory.Text(
			"inject.example.com||" + objSel),
	})
	effect := createCase(f, injectedText)
	for _, name := range []string{"api-1", "service-a-1"} {
		f.observe(inventory.CoreID(kube.KindReplicaSet, "shop", name),
			map[string]inventory.Value{
				kube.AttrTemplateParts:  inventory.Text(parts),
				kube.AttrTemplateLabels: inventory.Text("app=api"),
			})
	}
	return effect
}

// The webhook is blamed only for what it added: a refused volume the
// template declares, or a webhook whose selector skips the pods, leaves
// the namespace's own level as the cause.
func TestInjectedRefusalNeedsAnAddedPart(t *testing.T) {
	cases := map[string]func(*fixture) inventory.EntityID{
		"template declares the volume": func(f *fixture) inventory.EntityID {
			return injectedCase(f, "volume/agent-socket", "")
		},
		"webhook skips the pods": func(f *fixture) inventory.EntityID {
			return injectedCase(f, "volume/data", "inject=true")
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			effect := build(f)
			c, ok := f.explain().CauseOf(effect)
			if !ok || c.Row != "pod-security-rejects" {
				t.Fatalf("cause = %+v, want pod-security-rejects", c)
			}
		})
	}
}

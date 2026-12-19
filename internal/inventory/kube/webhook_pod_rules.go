package kube

import (
	"strings"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrWebhookPodRules lists, for a mutating webhook configuration, the
// webhooks that intercept the creation of pods, whatever their failure
// policy: one "<webhook>|<namespace selector>|<object selector>" line
// each, selectors in selector syntax, empty for none. A webhook that
// fails open still changes every pod it is called for.
const AttrWebhookPodRules = "webhook.pod.rules"

// podRuleFields is the number of fields of an AttrWebhookPodRules line.
const podRuleFields = 3

// maxPodRules bounds AttrWebhookPodRules.
const maxPodRules = 32

// withPodRules adds AttrWebhookPodRules for the webhooks of a mutating
// configuration that intercept pod creates.
func withPodRules(
	attrs map[string]inventory.Value, specs []hookSpec,
) map[string]inventory.Value {
	var lines []string
	for _, h := range specs {
		if createsPods(h.rules) {
			lines = append(lines, strings.Join([]string{h.name,
				hookSelectorText(h.nsSel), hookSelectorText(h.objSel)}, "|"))
		}
	}
	if len(lines) > maxPodRules {
		klog.V(2).InfoS("webhook pod rules left out: too many hooks",
			"component", "inventory", "hooks", len(lines),
			"limit", maxPodRules)
	}
	if len(lines) > 0 && len(lines) <= maxPodRules {
		attrs[AttrWebhookPodRules] = inventory.Text(
			strings.Join(lines, "\n"))
	}
	return attrs
}

// createsPods reports rules that intercept the creation of namespaced
// pods.
func createsPods(rules []admissionv1.RuleWithOperations) bool {
	for _, rule := range rules {
		if rule.Scope != nil && *rule.Scope == admissionv1.ClusterScope {
			continue
		}
		if coversCreate(rule.Operations) && coversCore(rule.APIGroups) &&
			coversPods(rule.Resources) {
			return true
		}
	}
	return false
}

func coversCreate(ops []admissionv1.OperationType) bool {
	for _, op := range ops {
		if op == admissionv1.Create || op == admissionv1.OperationAll {
			return true
		}
	}
	return false
}

func coversCore(groups []string) bool {
	for _, g := range groups {
		if g == "" || g == "*" {
			return true
		}
	}
	return false
}

func coversPods(resources []string) bool {
	for _, r := range resources {
		if r == "pods" || r == "*" || r == "*/*" {
			return true
		}
	}
	return false
}

// PodWebhooks are the webhooks of a mutating configuration that would be
// called for a pod created in namespace with podLabels. known is false
// when the configuration lists no pod rule or a selector cannot be
// judged: a namespace whose labels the model does not hold, a selector
// it cannot parse.
func PodWebhooks(
	model inventory.Reader, config inventory.Entity,
	namespace string, podLabels labels.Set,
) (names []string, known bool) {
	text := textOf(config, AttrWebhookPodRules)
	if text == "" {
		return nil, false
	}
	nsLabels, nsKnown := labelsOf(model,
		inventory.CoreID(KindNamespace, "", namespace))
	known = true
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Split(line, "|")
		if len(fields) != podRuleFields {
			known = false
			continue
		}
		hit, ok := podRuleMatches(fields[1], fields[2], nsLabels,
			nsKnown, podLabels)
		known = known && ok
		if hit {
			names = append(names, fields[0])
		}
	}
	return names, known
}

// podRuleMatches applies one webhook's selectors to a pod's namespace
// labels and its own labels.
func podRuleMatches(
	nsSel, objSel string, nsLabels labels.Set, nsKnown bool,
	podLabels labels.Set,
) (hit, known bool) {
	if nsSel != "" {
		sel, err := labels.Parse(nsSel)
		if err != nil || !nsKnown {
			return false, false
		}
		if !sel.Matches(nsLabels) {
			return false, true
		}
	}
	if objSel == "" {
		return true, true
	}
	sel, err := labels.Parse(objSel)
	if err != nil {
		return false, false
	}
	return sel.Matches(podLabels), true
}

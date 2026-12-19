package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ModeWebhookInjected is a mutating webhook configuration called for the
// pods a controller creates, whose creates Pod Security refused for a
// container or volume the controller's template does not declare: only
// a mutating webhook adds parts on the way in. It holds whatever the
// webhook's failure policy: one that fails open still mutates.
const ModeWebhookInjected detection.Mode = "Webhook.Injected"

// refusedParts finds the containers and volumes a Pod Security refusal
// quotes: `volume "x"`, `containers "a", "b"`, `pod or container "x"`.
var refusedParts = regexp.MustCompile(
	`\b(volume|container)s? ((?:"[^"]+"(?:, )?)+)`)

// quotedName is one quoted name of a refusedParts list.
var quotedName = regexp.MustCompile(`"([^"]+)"`)

// injectedModes are the pseudo modes of a mutating webhook configuration
// that added what Pod Security refused (ModeWebhookInjected).
func (v *view) injectedModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link == LinkAdmits && v.injectedInto(id, effect) {
		return pseudoFailing(ModeWebhookInjected)
	}
	return nil
}

// injectedInto reports a mutating webhook configuration with a webhook
// called for the pods effect creates, when Pod Security refused them for
// a part effect's template does not declare. Nothing links the refused
// part to the webhook that added it, so the configuration is blamed only
// when no other one may have changed those pods.
func (v *view) injectedInto(id, effect inventory.EntityID) bool {
	if id.Kind != kube.KindMutatingWebhook ||
		len(v.addedParts(effect)) == 0 {
		return false
	}
	called, unsure := v.podMutators(effect)
	return !unsure && len(called) == 1 && called[0] == id
}

// podMutators are the mutating webhook configurations with a webhook
// called for the pods effect creates. unsure is true when some other
// configuration's pod rules cannot be judged, or effect is not known:
// that configuration may have changed the pods too.
func (v *view) podMutators(
	effect inventory.EntityID,
) (called []inventory.EntityID, unsure bool) {
	workload, found := v.s.Model.Entity(effect)
	if !found {
		return nil, true
	}
	v.gate(effect, inventory.CoreID(kube.KindNamespace, "",
		effect.Namespace))
	pods := kube.ParseLabels(attrText(workload, kube.AttrTemplateLabels))
	for _, id := range v.s.Model.Entities(kube.KindMutatingWebhook) {
		config, present := v.s.Model.Entity(id)
		if !present {
			continue
		}
		hooks, known := kube.PodWebhooks(v.s.Model, config,
			effect.Namespace, pods)
		if len(hooks) > 0 {
			called = append(called, id)
		} else if !known &&
			attrText(config, kube.AttrWebhookPodRules) != "" {
			unsure = true
		}
	}
	return called, unsure
}

// addedParts are the parts ("volume/x", "container/y") a Pod Security
// refusal of effect's creates quotes that effect's template does not
// declare. It is empty when the template's parts are not known.
func (v *view) addedParts(effect inventory.EntityID) []string {
	text := v.text(effect)
	workload, ok := v.s.Model.Entity(effect)
	declared := attrText(workload, kube.AttrTemplateParts)
	if !ok || declared == "" || !hasSignal(SignalPodSecurity, text) {
		return nil
	}
	known := strings.Fields(declared)
	var out []string
	for _, part := range quotedParts(text) {
		if !containsFold(known, part) && !containsFold(out, part) {
			out = append(out, part)
		}
	}
	return out
}

// refusesAddedPart reports a Pod Security refusal of effect's creates
// that quotes a part effect's template does not declare.
func (v *view) refusesAddedPart(effect inventory.EntityID) bool {
	return len(v.addedParts(effect)) > 0
}

// quotedParts are the parts a Pod Security refusal quotes, in order.
func quotedParts(text string) []string {
	var out []string
	for _, m := range refusedParts.FindAllStringSubmatch(text, -1) {
		for _, name := range quotedName.FindAllStringSubmatch(m[2], -1) {
			out = append(out, m[1]+"/"+name[1])
		}
	}
	return out
}

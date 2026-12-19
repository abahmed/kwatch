package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// refusedNamespace is a restricted namespace whose Pod Security level
// refuses the creates of two ReplicaSets with text, whose templates
// declare only the volume "data". No webhook configuration is known.
func refusedNamespace(f *fixture, text string) inventory.EntityID {
	labelledNamespace(f, "pod-security.kubernetes.io/enforce=restricted")
	effect := createCase(f, text)
	for _, name := range []string{"api-1", "service-a-1"} {
		f.observe(inventory.CoreID(kube.KindReplicaSet, "shop", name),
			map[string]inventory.Value{
				kube.AttrTemplateParts:  inventory.Text("volume/data"),
				kube.AttrTemplateLabels: inventory.Text("app=api"),
			})
	}
	return effect
}

// A refusal of a part the template does not declare may be a webhook's
// doing: with the webhook list unreadable the namespace is not stated
// as the cause, and the message names what could not be read.
func TestUnreadableWebhooksHoldBackAnInjectedRefusal(t *testing.T) {
	f := newFixture(t)
	effect := refusedNamespace(f, injectedText)
	requireCause(t, f.explain(), effect, "namespace//shop")
	f = newFixture(t)
	effect = refusedNamespace(f, injectedText)
	e := Explain(hide(f.snapshot(), kube.KindMutatingWebhook))
	requireHeld(t, e, effect, rootcause.UnverifiedScope(
		inventory.EntityID{Kind: kube.KindMutatingWebhook}))
}

// A refusal of what the template declares is the namespace's own doing
// whether or not webhooks can be read.
func TestUnreadableWebhooksLeaveAPlainRefusalStated(t *testing.T) {
	f := newFixture(t)
	effect := refusedNamespace(f, podSecurityText)
	e := Explain(hide(f.snapshot(), kube.KindMutatingWebhook))
	requireCause(t, e, effect, "namespace//shop")
}

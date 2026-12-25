package kube

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrHostNetwork marks a pod on the node's network, which pod policies
// do not govern.
const AttrHostNetwork = "pod.hostNetwork"

// Sidecar proxies the meshes inject.
const (
	istioProxy   = "istio-proxy"
	linkerdProxy = "linkerd-proxy"
)

// meshPod is what policy rules match a pod by.
type meshPod struct {
	podFacts
	account    string
	containers []string
	hostNet    bool
}

func meshPodOf(r inventory.Reader, id inventory.EntityID) (meshPod, bool) {
	facts, ok := podFactsOf(r, id)
	if !ok {
		return meshPod{}, false
	}
	pod := meshPod{podFacts: facts, account: "default"}
	entity, _ := r.Entity(id)
	pod.hostNet, _ = entity.Attributes[AttrHostNetwork].Value.AsBool()
	for _, ref := range r.Related(id, inventory.References,
		inventory.Outgoing) {
		if ref.Kind == KindAccount {
			pod.account = ref.Name
		}
	}
	for _, c := range r.Related(id, inventory.PartOf, inventory.Incoming) {
		_, name, _ := strings.Cut(c.Name, "/")
		pod.containers = append(pod.containers, name)
	}
	return pod, true
}

// has reports a container of the pod.
func (p meshPod) has(container string) bool {
	for _, name := range p.containers {
		if name == container {
			return true
		}
	}
	return false
}

// policiesOf lists the objects of one group and kind in namespace ("" for
// cluster-scoped ones).
func policiesOf(
	r inventory.Reader, group string, kind inventory.Kind, namespace string,
) []inventory.Entity {
	var out []inventory.Entity
	for _, id := range r.EntitiesIn(kind, namespace) {
		if id.Group != group || id.Namespace != namespace {
			continue
		}
		if e, ok := r.Entity(id); ok {
			out = append(out, e)
		}
	}
	return out
}

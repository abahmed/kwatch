package alertmanager

import (
	"fmt"

	"github.com/abahmed/kwatch/internal/redact"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Reasons shown on the dashboard for an alert that found no object.
const (
	ReasonNoLabels  = "No workload labels on this alert."
	ReasonOutside   = "Outside the namespaces kwatch is set to watch."
	ReasonPodGone   = "Pod no longer exists."
	reasonNotFound  = "%s not found in the cluster kwatch watches."
	maxOwnerDepth   = 6
	maxServicePods  = 50
	unresolvedLabel = "namespace/name"
)

// Resolution is where an alert landed.
type Resolution struct {
	// Object is the most specific object the labels named and the
	// inventory holds; zero when none.
	Object inventory.EntityID
	// Chain is Object followed by its owners, up to the workload.
	Chain []inventory.EntityID
	// Reason says why nothing resolved.
	Reason string
}

// Matched reports that an object was found.
func (r Resolution) Matched() bool { return r.Object != (inventory.EntityID{}) }

// Resolver looks labels up in kwatch's live inventory only. It never
// lists the cluster and never guesses a kind from a name.
type Resolver struct {
	model inventory.Reader
}

// NewResolver builds a resolver over the inventory.
func NewResolver(model inventory.Reader) *Resolver {
	return &Resolver{model: model}
}

// workloadKinds are tried in this order when several labels are set.
var workloadKinds = []struct {
	kind inventory.Kind
	name func(Target) string
}{
	{kube.KindDeployment, func(t Target) string { return t.Deployment }},
	{kube.KindStatefulSet, func(t Target) string { return t.StatefulSet }},
	{kube.KindDaemonSet, func(t Target) string { return t.DaemonSet }},
	{kube.KindCronJob, func(t Target) string { return t.CronJob }},
	{kube.KindJob, func(t Target) string { return t.Job }},
}

// Resolve applies the order: pod, workload, node, service.
func (r *Resolver) Resolve(t Target) Resolution {
	if t.Empty() || (t.Namespace == "" && t.Node == "") {
		return Resolution{Reason: ReasonNoLabels}
	}
	if t.Namespace != "" && t.Pod != "" {
		id := inventory.CoreID(kube.KindPod, t.Namespace, t.Pod)
		if r.model.Exists(id) {
			return r.found(id)
		}
	}
	if t.Namespace != "" {
		for _, w := range workloadKinds {
			if name := w.name(t); name != "" {
				id := inventory.CoreID(w.kind, t.Namespace, name)
				if r.model.Exists(id) {
					return r.found(id)
				}
			}
		}
	}
	if t.Node != "" {
		id := inventory.CoreID(kube.KindNode, "", t.Node)
		if r.model.Exists(id) {
			return r.found(id)
		}
	}
	if t.Namespace != "" && t.Service != "" {
		id := inventory.CoreID(kube.KindService, t.Namespace, t.Service)
		if r.model.Exists(id) {
			return r.foundService(id)
		}
	}
	return Resolution{Reason: r.notFound(t)}
}

func (r *Resolver) notFound(t Target) string {
	if t.Pod != "" && !t.hasWorkload() && t.Node == "" && t.Service == "" {
		return ReasonPodGone
	}
	name := firstNonEmpty(t.Pod, t.Deployment, t.StatefulSet, t.DaemonSet,
		t.CronJob, t.Job, t.Service, t.Node)
	if name == "" {
		return ReasonNoLabels
	}
	name = clip(redact.Evidence(name), maxName)
	ns := clip(redact.Evidence(t.Namespace), maxName)
	if ns == "" {
		return fmt.Sprintf(reasonNotFound, name)
	}
	return fmt.Sprintf(reasonNotFound, ns+"/"+name)
}

func (t Target) hasWorkload() bool {
	return firstNonEmpty(t.Deployment, t.StatefulSet, t.DaemonSet,
		t.CronJob, t.Job) != ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (r *Resolver) found(id inventory.EntityID) Resolution {
	return Resolution{Object: id, Chain: r.chain(id)}
}

// foundService resolves a Service and the workload it selects, when the
// selected pods share one.
func (r *Resolver) foundService(id inventory.EntityID) Resolution {
	res := Resolution{Object: id, Chain: []inventory.EntityID{id}}
	pods := r.model.Related(id, inventory.Selects, inventory.Outgoing)
	if len(pods) > maxServicePods {
		pods = pods[:maxServicePods]
	}
	var top inventory.EntityID
	for _, pod := range pods {
		chain := r.chain(pod)
		last := chain[len(chain)-1]
		if top != (inventory.EntityID{}) && top != last {
			return res
		}
		top = last
	}
	if top != (inventory.EntityID{}) && top.Kind != kube.KindPod {
		res.Chain = append(res.Chain, top)
	}
	return res
}

// chain is id followed by its owners.
func (r *Resolver) chain(id inventory.EntityID) []inventory.EntityID {
	out := []inventory.EntityID{id}
	for i := 0; i < maxOwnerDepth; i++ {
		owners := r.model.Related(id, inventory.OwnedBy, inventory.Outgoing)
		if len(owners) == 0 {
			break
		}
		id = owners[0]
		out = append(out, id)
	}
	return out
}

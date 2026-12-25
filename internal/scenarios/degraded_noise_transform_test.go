package scenarios

import (
	"slices"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// Noise transforms add innocent activity shortly before the first
// failure: nothing is lost, but a recent change is there to be wrongly
// blamed. The changes are those the real schemas record. An edit of a
// Deployment's own labels or annotations is not among them (see
// TestWorkloadMetadataEditRecordsNoChange), so the workload's own
// metadata edit is a label on one of its failing pods.

const (
	noiseNodeFamily     = "noise-node-label"
	noisePodFamily      = "noise-pod-label"
	noiseNeighbourClass = "noise-neighbours"
)

// noiseLead is how long before the first failure the activity happens.
const noiseLead = time.Minute

// noiseHorizon is how far past the log a failure may start.
const noiseHorizon = 24 * time.Hour

// noiseSite is where the scenario fails: when it starts, the first
// failing pod and its node, and a namespace with a failure.
type noiseSite struct {
	at        time.Time
	pod, node inventory.EntityID
	namespace string
}

// noiseSiteOf reads the site from the undegraded replay. ok is false
// when nothing fails after the start, so no change can precede it, or
// when the failure starts long after the log ends.
func noiseSiteOf(in degradeInput) (noiseSite, bool) {
	onset, failing := failures(in)
	start := in.log.Start
	if !onset.After(start) || len(failing) == 0 ||
		onset.After(lastAt(in.log).Add(noiseHorizon)) {
		return noiseSite{}, false
	}
	at := onset.Add(-noiseLead)
	if half := start.Add(onset.Sub(start) / 2); at.Before(half) {
		at = half
	}
	site := noiseSite{at: at}
	owners := ownershipOf(in.log)
	pods := map[string]bool{}
	for _, id := range failing {
		if site.namespace == "" {
			site.namespace = id.Namespace
		}
		for _, key := range append([]string{id.String()},
			owners[id.String()]...) {
			pods[key] = true
		}
	}
	site.pod, site.node = failingPodOnNode(in.log, pods, at)
	return site, true
}

// failures lists the entities that fail and when the first one began.
func failures(in degradeInput) (time.Time, []inventory.EntityID) {
	var onset time.Time
	set := map[string]inventory.EntityID{}
	note := func(id inventory.EntityID, at time.Time) {
		set[id.String()] = id
		if onset.IsZero() || at.Before(onset) {
			onset = at
		}
	}
	for _, en := range in.log.Entries {
		if isNote(en) && en.Observation.Note.Warning {
			note(en.Observation.Entity, en.At)
		}
	}
	for _, p := range in.base.Incidents {
		for key, f := range p.Members {
			if !f.Advisory && !f.Since.IsZero() {
				note(key.Entity, f.Since)
			}
		}
	}
	var keys []string
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]inventory.EntityID, 0, len(keys))
	for _, key := range keys {
		out = append(out, set[key])
	}
	return onset, out
}

// failingPodOnNode is the first failing pod that, by at, was observed
// on a node that was observed too.
func failingPodOnNode(
	log replay.Log, failing map[string]bool, at time.Time,
) (pod, node inventory.EntityID) {
	seen := map[inventory.EntityID]bool{}
	for _, en := range log.Entries {
		o := en.Observation
		if en.At.After(at) {
			break
		}
		if o.Kind == inventory.Observed {
			seen[o.Entity] = true
		}
		if pod.Name == "" && o.Kind == inventory.Related &&
			o.Relation == inventory.RunsOn && o.Entity.Kind == kube.KindPod &&
			failing[o.Entity.String()] && len(o.Targets) > 0 {
			pod, node = o.Entity, o.Targets[0]
		}
	}
	if !seen[pod] {
		pod = inventory.EntityID{}
	}
	if !seen[node] {
		node = inventory.EntityID{}
	}
	return pod, node
}

// noiseVariant merges the observations of the noise into the log.
func (in degradeInput) noiseVariant(
	family, label string, noise ...replay.Entry,
) []degradation {
	added := replay.Log{Entries: noise}
	merged := merge(in.log.Start, in.log, added)
	return in.variant(family, label,
		edit{entries: merged.Entries, changed: len(noise)})
}

// changedBy is the Changed observation the real schema records for one
// update, and none of the state it would describe.
func changedBy(
	schema kube.Schema, old, new metav1.Object, at time.Time,
) []replay.Entry {
	var out []replay.Entry
	before, after := old.(runtime.Object), new.(runtime.Object)
	for _, o := range kube.NewTranslator(schema).Updated(before, after,
		at) {
		if o.Kind == inventory.Changed {
			out = append(out, replay.Entry{At: at, Observation: o})
		}
	}
	return out
}

// noiseNodeDegradations label the node that runs a failing pod.
func noiseNodeDegradations(in degradeInput) []degradation {
	site, ok := noiseSiteOf(in)
	if !ok || site.node.Name == "" {
		return nil
	}
	old := &corev1.Node{ObjectMeta: metav1.ObjectMeta{
		Name: site.node.Name, UID: "noise", ResourceVersion: "1"}}
	new := old.DeepCopy()
	new.ResourceVersion = "2"
	new.Labels = map[string]string{"team": "payments"}
	return in.noiseVariant(noiseNodeFamily, "labels.team on the node",
		changedBy(kube.NodeSchema{}, old, new, site.at)...)
}

// noisePodDegradations label a failing pod by hand.
func noisePodDegradations(in degradeInput) []degradation {
	site, ok := noiseSiteOf(in)
	if !ok || site.pod.Name == "" {
		return nil
	}
	var last *replay.Entry
	for i, en := range in.log.Entries {
		if en.At.After(site.at) {
			break
		}
		if en.Observation.Kind == inventory.Observed &&
			en.Observation.Entity == site.pod {
			last = &in.log.Entries[i]
		}
	}
	old := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: site.pod.Name, Namespace: site.pod.Namespace,
		UID: "noise", ResourceVersion: "1",
		Labels: parseLabels(last.Observation.Attributes)}}
	new := old.DeepCopy()
	new.ResourceVersion = "2"
	new.Labels["team"] = "payments"
	seen := *last
	seen.At, seen.Observation.At = site.at, site.at
	seen.Observation.Attributes = relabelled(seen.Observation.Attributes,
		new.Labels)
	return in.noiseVariant(noisePodFamily, "labels.team on a failing pod",
		append([]replay.Entry{seen},
			changedBy(kube.PodSchema{}, old, new, site.at)...)...)
}

func parseLabels(
	attrs map[string]inventory.Value,
) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(
		attrs[kube.AttrLabels].AsText(), ",") {
		if k, v, ok := strings.Cut(part, "="); ok {
			out[k] = v
		}
	}
	return out
}

// relabelled copies attrs with the labels as a schema writes them.
func relabelled(
	attrs map[string]inventory.Value, labels map[string]string,
) map[string]inventory.Value {
	parts := make([]string, 0, len(labels))
	for k, v := range labels {
		parts = append(parts, k+"="+v)
	}
	slices.Sort(parts)
	out := map[string]inventory.Value{}
	for k, v := range attrs {
		out[k] = v
	}
	out[kube.AttrLabels] = inventory.Text(strings.Join(parts, ","))
	return out
}

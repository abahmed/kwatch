package kube

import (
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrOptionalRefs lists the Secrets and ConfigMaps a pod references only
// as optional, as sorted "kind/name" entries joined by commas. The
// references relation still links them, so changes to them reach their
// consumers, but their absence does not break the pod.
const AttrOptionalRefs = "references.optional"

// OptionalReference reports whether pod references ref only as optional.
func OptionalReference(pod inventory.Entity, ref inventory.EntityID) bool {
	attribute, ok := pod.Attribute(AttrOptionalRefs)
	if !ok {
		return false
	}
	want := string(ref.Kind) + "/" + ref.Name
	for _, entry := range strings.Split(attribute.Value.AsText(), ",") {
		if entry == want {
			return true
		}
	}
	return false
}

// PodSchema describes Pods and their containers.
type PodSchema struct{}

// Kind implements Schema.
func (PodSchema) Kind() inventory.Kind { return KindPod }

// RelationTypes implements Schema.
func (PodSchema) RelationTypes() []inventory.RelationType {
	return []inventory.RelationType{
		inventory.OwnedBy, inventory.RunsOn, inventory.References,
		inventory.Mounts, inventory.Pulls, inventory.Calls,
	}
}

// Describe implements Schema.
func (PodSchema) Describe(obj any) (Description, bool) {
	pod, ok := obj.(*corev1.Pod)
	if !ok {
		return Description{}, false
	}
	id := objectID(KindPod, pod)
	rel := relations{}
	rel.add(inventory.OwnedBy, ownerIDs(pod)...)
	rel.add(inventory.RunsOn,
		inventory.CoreID(KindNode, "", pod.Spec.NodeName))
	rel.add(inventory.References, podReferences(pod)...)
	rel.add(inventory.References, csiReferences(pod)...)
	rel.add(inventory.Mounts, podClaims(pod)...)
	rel.add(inventory.Pulls, podImages(pod)...)
	rel.add(inventory.Calls, podDependencies(pod)...)
	serviceCalls := podServiceCalls(pod)
	rel.add(inventory.Calls, serviceCallIDs(serviceCalls)...)
	attrs := podAttributes(pod)
	setPriority(attrs, pod)
	setFinalizers(attrs, pod)
	if refs := envConfigRefs(pod); len(refs) > 0 {
		attrs[AttrConfigEnvRefs] = inventory.Text(strings.Join(refs, ","))
	}
	if len(serviceCalls) > 0 {
		attrs[AttrServiceCalls] = inventory.Text(
			serviceCallsText(serviceCalls))
		setServiceSettings(attrs, pod)
	}
	return Description{
		ID: id, UID: string(pod.UID),
		AltUID:     pod.Annotations[corev1.MirrorPodAnnotationKey],
		Attributes: attrs,
		Relations:  rel,
		Children: append(containerDescriptions(pod, id),
			ephemeralDescriptions(pod)...),
	}, true
}

// Diff implements Schema. Pod specs are nearly immutable; deletion,
// resize requests and label edits (which decide what selects the pod)
// are the meaningful changes.
func (PodSchema) Diff(old, new any) []inventory.FieldChange {
	before, ok1 := old.(*corev1.Pod)
	after, ok2 := new.(*corev1.Pod)
	if !ok1 || !ok2 {
		return nil
	}
	var fields []inventory.FieldChange
	if before.DeletionTimestamp == nil && after.DeletionTimestamp != nil {
		fields = append(fields, inventory.FieldChange{
			Path: "metadata.deletionTimestamp", After: "set",
		})
	}
	fields = append(fields, resourceDiff(before, after)...)
	if b, a := labelText(before.Labels), labelText(after.Labels); b != a {
		fields = append(fields, inventory.FieldChange{
			Path: "metadata.labels", Before: b, After: a,
		})
	}
	return fields
}

func podAttributes(pod *corev1.Pod) map[string]inventory.Value {
	attrs := map[string]inventory.Value{
		AttrPhase:    inventory.Text(string(pod.Status.Phase)),
		AttrDeleting: inventory.Bool(pod.DeletionTimestamp != nil),
		AttrQoS:      inventory.Text(string(pod.Status.QOSClass)),
		AttrLabels:   inventory.Text(labelText(pod.Labels)),
	}
	if scrape := scrapeText(pod.Annotations); scrape != "" {
		attrs[AttrScrape] = inventory.Text(scrape)
	}
	if pod.Status.Reason != "" {
		attrs[AttrReason] = inventory.Text(pod.Status.Reason)
	}
	if pod.DeletionTimestamp != nil {
		attrs[AttrDeletionTime] = inventory.Time(pod.DeletionTimestamp.Time)
	}
	if grace := terminationGrace(pod); grace != nil {
		attrs[AttrTerminationGrace] = inventory.Number(float64(*grace))
	}
	if pod.Status.Message != "" {
		attrs[AttrMessage] = inventory.Text(evidenceText(pod.Status.Message))
	}
	if pod.Status.StartTime != nil {
		attrs[AttrStartTime] = inventory.Time(pod.Status.StartTime.Time)
	}
	if pod.Status.PodIP != "" {
		attrs[AttrPodIP] = inventory.Text(pod.Status.PodIP)
	}
	if !pod.CreationTimestamp.IsZero() {
		attrs[AttrCreated] = inventory.Time(pod.CreationTimestamp.Time)
	}
	if started := newestContainerStart(pod); !started.IsZero() {
		attrs[AttrContainersStarted] = inventory.Time(started)
	}
	setPodConditions(attrs, pod)
	setReadinessGates(attrs, pod)
	for name, text := range map[string]string{
		AttrOptionalRefs: optionalReferences(pod),
		AttrFrozenConfig: frozenConfig(pod),
		AttrOwnResolver:  ownResolver(pod.Spec),
		AttrAddressEnv:   addressEnv(pod),
		AttrDriverNames:  driverNames(pod),
	} {
		if text != "" {
			attrs[name] = inventory.Text(text)
		}
	}
	setPortMatchAttributes(attrs, pod)
	setSpecAttributes(attrs, pod)
	setVolumeRefAttributes(attrs, pod)
	return attrs
}

// setPodConditions records the pod's conditions and its readiness.
func setPodConditions(attrs map[string]inventory.Value, pod *corev1.Pod) {
	conditions := make([]condition, 0, len(pod.Status.Conditions))
	for _, c := range pod.Status.Conditions {
		conditions = append(conditions, condition{
			Type: string(c.Type), Status: string(c.Status),
			Reason: c.Reason, Message: c.Message,
			Since: c.LastTransitionTime.Time,
		})
		if c.Type == corev1.PodReady {
			attrs[AttrReady] = inventory.Bool(
				c.Status == corev1.ConditionTrue,
			)
			if !c.LastTransitionTime.IsZero() {
				attrs[AttrReadySince] = inventory.Time(
					c.LastTransitionTime.Time)
			}
		}
	}
	setConditions(attrs, conditions)
}

// newestContainerStart is when the pod's latest container started, running
// or not; zero when none has.
func newestContainerStart(pod *corev1.Pod) time.Time {
	var newest time.Time
	for _, s := range pod.Status.ContainerStatuses {
		for _, at := range []time.Time{
			startOf(s.State), startOf(s.LastTerminationState),
		} {
			if at.After(newest) {
				newest = at
			}
		}
	}
	return newest
}

func startOf(state corev1.ContainerState) time.Time {
	switch {
	case state.Running != nil:
		return state.Running.StartedAt.Time
	case state.Terminated != nil:
		return state.Terminated.StartedAt.Time
	}
	return time.Time{}
}

// podRef is one Secret or ConfigMap reference and whether the pod starts
// without the object.
type podRef struct {
	kind     inventory.Kind
	name     string
	optional bool
}

// refSink collects references; nil optional flags mean required.
type refSink func(kind inventory.Kind, name string, optional *bool)

func podReferences(pod *corev1.Pod) []inventory.EntityID {
	ns := pod.Namespace
	var out []inventory.EntityID
	for _, ref := range configReferences(pod) {
		out = append(out, inventory.CoreID(ref.kind, ns, ref.name))
	}
	if account := pod.Spec.ServiceAccountName; account != "" {
		out = append(out, inventory.CoreID(KindAccount, ns, account))
	}
	if name := pod.Spec.PriorityClassName; name != "" {
		out = append(out, inventory.CoreID(KindPriorityClass, "", name))
	}
	if pod.Spec.RuntimeClassName != nil {
		out = append(out, inventory.CoreID(
			KindRuntimeClass, "", *pod.Spec.RuntimeClassName,
		))
	}
	return out
}

// configReferences lists the pod's Secret and ConfigMap references in
// spec order. An image pull Secret is optional: the kubelet only warns
// when it cannot read one and pulls without it, which works for any
// image the node may pull anyway. Its absence matters only when a pull
// is refused for want of a login, which the pull failure itself shows.
func configReferences(pod *corev1.Pod) []podRef {
	var out []podRef
	tolerated := true
	add := func(kind inventory.Kind, name string, optional *bool) {
		out = append(out, podRef{
			kind: kind, name: name,
			optional: optional != nil && *optional,
		})
	}
	for _, ref := range pod.Spec.ImagePullSecrets {
		add(KindSecret, ref.Name, &tolerated)
	}
	for _, volume := range pod.Spec.Volumes {
		volumeReferences(volume, add)
	}
	forEachContainer(pod, func(c corev1.Container, _ bool) {
		containerReferences(c, add)
	})
	return out
}

// optionalReferences lists the references that are optional everywhere
// the pod uses them; one required use makes the object required.
func optionalReferences(pod *corev1.Pod) string {
	required := map[string]bool{}
	optional := map[string]bool{}
	for _, ref := range configReferences(pod) {
		key := string(ref.kind) + "/" + ref.name
		if ref.optional {
			optional[key] = true
		} else {
			required[key] = true
		}
	}
	var out []string
	for key := range optional {
		if !required[key] {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func volumeReferences(volume corev1.Volume, add refSink) {
	switch {
	case volume.Secret != nil:
		add(KindSecret, volume.Secret.SecretName, volume.Secret.Optional)
	case volume.ConfigMap != nil:
		add(KindConfigMap, volume.ConfigMap.Name, volume.ConfigMap.Optional)
	case volume.Projected != nil:
		for _, source := range volume.Projected.Sources {
			if source.Secret != nil {
				add(KindSecret, source.Secret.Name, source.Secret.Optional)
			}
			if source.ConfigMap != nil {
				add(KindConfigMap, source.ConfigMap.Name,
					source.ConfigMap.Optional)
			}
		}
	}
}

func containerReferences(c corev1.Container, add refSink) {
	for _, from := range c.EnvFrom {
		if ref := from.SecretRef; ref != nil {
			add(KindSecret, ref.Name, ref.Optional)
		}
		if ref := from.ConfigMapRef; ref != nil {
			add(KindConfigMap, ref.Name, ref.Optional)
		}
	}
	for _, env := range c.Env {
		if env.ValueFrom == nil {
			continue
		}
		if ref := env.ValueFrom.SecretKeyRef; ref != nil {
			add(KindSecret, ref.Name, ref.Optional)
		}
		if ref := env.ValueFrom.ConfigMapKeyRef; ref != nil {
			add(KindConfigMap, ref.Name, ref.Optional)
		}
	}
}

func podClaims(pod *corev1.Pod) []inventory.EntityID {
	var out []inventory.EntityID
	for _, volume := range pod.Spec.Volumes {
		if claim := volume.PersistentVolumeClaim; claim != nil {
			out = append(out, inventory.CoreID(
				KindPVC, pod.Namespace, claim.ClaimName,
			))
		}
	}
	return out
}

func podImages(pod *corev1.Pod) []inventory.EntityID {
	var out []inventory.EntityID
	forEachContainer(pod, func(c corev1.Container, _ bool) {
		out = append(out, inventory.CoreID(KindImage, "", c.Image))
	})
	return out
}

// forEachContainer visits init containers first, then regular ones.
func forEachContainer(pod *corev1.Pod, visit func(corev1.Container, bool)) {
	for _, c := range pod.Spec.InitContainers {
		visit(c, true)
	}
	for _, c := range pod.Spec.Containers {
		visit(c, false)
	}
}

// terminationGrace is the grace a pod's containers get to stop: the one
// its deletion was given (metadata.deletionGracePeriodSeconds) while it
// is being deleted, else its spec's.
func terminationGrace(pod *corev1.Pod) *int64 {
	if pod.DeletionTimestamp != nil && pod.DeletionGracePeriodSeconds != nil {
		return pod.DeletionGracePeriodSeconds
	}
	return pod.Spec.TerminationGracePeriodSeconds
}

package kube

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// TemplateHash fingerprints a pod template. A rollout is a template change;
// replica and metadata edits leave the hash unchanged.
func TemplateHash(template *corev1.PodTemplateSpec) string {
	if template == nil {
		return ""
	}
	data, err := json.Marshal(template)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:6])
}

// templateDiff explains a template change in terms a reader recognises:
// images, referenced config, resources, probes. Anything else is reported
// as a generic template change.
func templateDiff(
	before, after *corev1.PodTemplateSpec,
) []inventory.FieldChange {
	if before == nil || after == nil ||
		TemplateHash(before) == TemplateHash(after) {
		return nil
	}
	var fields []inventory.FieldChange
	fields = append(fields, imageChanges(before, after)...)
	fields = append(fields, referenceChanges(before, after)...)
	oldPod := &corev1.Pod{Spec: before.Spec}
	newPod := &corev1.Pod{Spec: after.Spec}
	fields = append(fields, resourceDiff(oldPod, newPod)...)
	fields = append(fields, containerFieldChanges(before, after)...)
	fields = append(fields, volumeChanges(before, after)...)
	fields = append(fields, podSettingChanges(before, after)...)
	fields = append(fields, restartMarkChanges(before, after)...)
	if len(fields) == 0 {
		fields = append(fields, inventory.FieldChange{
			Path:   "spec.template",
			Before: TemplateHash(before), After: TemplateHash(after),
		})
	}
	return fields
}

const restartedAtAnnotation = "kubectl.kubernetes.io/restartedAt"

// reloaderAnnotation is the pod template annotation Reloader (Stakater)
// sets, with the "annotations" strategy it uses by default, to restart
// the pods of a workload whose ConfigMap or Secret changed. Its value is
// JSON naming that object. The tool's writes are also attributed by
// their field manager, "Reloader" (Attribute).
const reloaderAnnotation = "reloader.stakater.com/last-reloaded-from"

// A restartMark is a pod template annotation that a tool or a person
// changes only to restart the pods: the change is the cause of the
// rollout, and says so in its path.
type restartMark struct {
	annotation string
	path       string
	// words renders the annotation's value for the reader.
	words func(value string) string
}

// restartMarks are the pod template annotations that restart pods.
var restartMarks = []restartMark{
	{annotation: restartedAtAnnotation, path: "template.restartedAt",
		words: func(value string) string { return value }},
	{annotation: reloaderAnnotation, path: "template.reloadedFrom",
		words: reloaderSource},
}

// AttrTemplateContent is on a ReplicaSet: the hash of its pod template
// without the label its controller adds and without the restart marks.
// Two ReplicaSets that share it run the same pods: the newer one only
// restarted them.
const AttrTemplateContent = "template.content"

// templateContentHash is TemplateHash of what the pods run.
func templateContentHash(template *corev1.PodTemplateSpec) string {
	plain := template.DeepCopy()
	for _, mark := range restartMarks {
		delete(plain.Annotations, mark.annotation)
	}
	if len(plain.Annotations) == 0 {
		plain.Annotations = nil
	}
	delete(plain.Labels, appsv1.DefaultDeploymentUniqueLabelKey)
	return TemplateHash(plain)
}

// restartMarkChanges are the restart marks that differ between two pod
// templates.
func restartMarkChanges(
	before, after *corev1.PodTemplateSpec,
) []inventory.FieldChange {
	var fields []inventory.FieldChange
	for _, mark := range restartMarks {
		value := after.Annotations[mark.annotation]
		if value != before.Annotations[mark.annotation] {
			fields = append(fields, inventory.FieldChange{
				Path: mark.path, After: mark.words(value),
			})
		}
	}
	return fields
}

// reloaderSource words the value of reloaderAnnotation as "configmap
// app-config": the object whose change restarted the pods. A value that
// is not Reloader's JSON is kept as it is, bounded.
func reloaderSource(value string) string {
	var source struct {
		Type string `json:"type"`
		Name string `json:"name"`
	}
	if json.Unmarshal([]byte(value), &source) != nil ||
		strings.TrimSpace(source.Name) == "" {
		return evidenceText(value)
	}
	return strings.ToLower(strings.TrimSpace(source.Type)) + " " +
		evidenceText(strings.TrimSpace(source.Name))
}

func imageChanges(
	before, after *corev1.PodTemplateSpec,
) []inventory.FieldChange {
	old := containerImages(before)
	next := containerImages(after)
	var fields []inventory.FieldChange
	for _, name := range sortedKeys(next) {
		image := next[name]
		if previous := old[name]; previous != image {
			fields = append(fields, inventory.FieldChange{
				Path:   "containers[" + name + "].image",
				Before: previous, After: image,
			})
		}
	}
	return fields
}

// TemplateImages lists the distinct images of a pod template's
// containers, init containers included, sorted.
func TemplateImages(template *corev1.PodTemplateSpec) []string {
	set := map[string]string{}
	for _, image := range containerImages(template) {
		set[image] = image
	}
	return sortedKeys(set)
}

func containerImages(
	template *corev1.PodTemplateSpec,
) map[string]string {
	images := make(map[string]string)
	pod := &corev1.Pod{Spec: template.Spec}
	forEachContainer(pod, func(c corev1.Container, _ bool) {
		images[c.Name] = c.Image
	})
	return images
}

func referenceChanges(
	before, after *corev1.PodTemplateSpec,
) []inventory.FieldChange {
	old := referenceSet(before)
	next := referenceSet(after)
	if old == next {
		return nil
	}
	return []inventory.FieldChange{{
		Path: "template.references", Before: old, After: next,
	}}
}

func referenceSet(template *corev1.PodTemplateSpec) string {
	ids := podReferences(&corev1.Pod{Spec: template.Spec})
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, string(id.Kind)+"/"+id.Name)
	}
	sort.Strings(names)
	return strings.Join(uniqueStrings(names), ",")
}

func uniqueStrings(values []string) []string {
	out := values[:0]
	for i, value := range values {
		if i == 0 || values[i-1] != value {
			out = append(out, value)
		}
	}
	return out
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

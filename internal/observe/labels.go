package observe

import (
	"slices"
	"strconv"
)

// LabelScheme names the labels that identify a container's streams.
type LabelScheme struct {
	Namespace, Pod, Container string
}

// complete reports a scheme with the namespace and pod labels, the least
// a selector needs.
func (s LabelScheme) complete() bool {
	return s.Namespace != "" && s.Pod != ""
}

// labelSchemes are the labelling conventions of the common collectors,
// in the order they are tried: the classic scrape labels, the
// OpenTelemetry names, and the Kubernetes names of fluent-bit.
var labelSchemes = []LabelScheme{
	{Namespace: "namespace", Pod: "pod", Container: "container"},
	{Namespace: "k8s_namespace_name", Pod: "k8s_pod_name",
		Container: "k8s_container_name"},
	{Namespace: "kubernetes_namespace_name", Pod: "kubernetes_pod_name",
		Container: "kubernetes_container_name"},
}

// PickScheme chooses the scheme whose namespace and pod labels the
// backend lists. A configured override wins when it is complete.
func PickScheme(names []string, override LabelScheme) (LabelScheme, bool) {
	if override.complete() {
		return override, true
	}
	for _, s := range labelSchemes {
		if slices.Contains(names, s.Namespace) &&
			slices.Contains(names, s.Pod) {
			if !slices.Contains(names, s.Container) {
				s.Container = ""
			}
			return s, true
		}
	}
	return LabelScheme{}, false
}

// Selector is the LogQL stream selector of a pod's container; container
// may be empty for every container of the pod. Values are quoted, so a
// name cannot end the selector.
func (s LabelScheme) Selector(namespace, pod, container string) string {
	out := "{" + s.Namespace + "=" + strconv.Quote(namespace) +
		"," + s.Pod + "=" + strconv.Quote(pod)
	if container != "" && s.Container != "" {
		out += "," + s.Container + "=" + strconv.Quote(container)
	}
	return out + "}"
}

// QuoteLabel quotes a label value for a PromQL or LogQL selector.
func QuoteLabel(v string) string { return strconv.Quote(v) }

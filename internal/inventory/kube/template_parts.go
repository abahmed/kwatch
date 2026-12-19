package kube

import (
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

// AttrTemplateParts lists the containers (init containers included) and
// volumes a workload's pod template declares, as "container/<name>" and
// "volume/<name>", space-separated and sorted. An admission error that
// quotes a part the template does not declare was refused for something
// added on the way in, by a mutating webhook.
const AttrTemplateParts = "template.parts"

// maxTemplateParts bounds AttrTemplateParts. A template past it is not
// described at all: a partial list would make declared parts look added.
const maxTemplateParts = 64

// Prefixes of the entries of AttrTemplateParts.
const (
	PartContainer = "container/"
	PartVolume    = "volume/"
)

// TemplateParts are the entries of AttrTemplateParts for a template, or
// nil when there are more than maxTemplateParts.
func TemplateParts(template *corev1.PodTemplateSpec) []string {
	var out []string
	pod := &corev1.Pod{Spec: template.Spec}
	forEachContainer(pod, func(c corev1.Container, _ bool) {
		out = append(out, PartContainer+c.Name)
	})
	for _, v := range template.Spec.Volumes {
		out = append(out, PartVolume+v.Name)
	}
	if len(out) > maxTemplateParts {
		return nil
	}
	sort.Strings(out)
	return out
}

// templatePartsText is the value of AttrTemplateParts, "" when the
// template is not described.
func templatePartsText(template *corev1.PodTemplateSpec) string {
	return strings.Join(TemplateParts(template), " ")
}

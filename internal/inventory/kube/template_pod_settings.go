package kube

import (
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// podSettings are the settings of a pod template outside its containers
// that decide where the pod runs and what it can reach, worded.
var podSettings = []struct {
	path  string
	words func(spec corev1.PodSpec) string
}{
	{"template.dnsPolicy", func(s corev1.PodSpec) string {
		// None is only valid with a dnsConfig, which says more.
		if s.DNSPolicy == corev1.DNSClusterFirst ||
			s.DNSPolicy == corev1.DNSNone && s.DNSConfig != nil {
			return ""
		}
		return string(s.DNSPolicy)
	}},
	{TemplateDNSConfig, func(s corev1.PodSpec) string {
		return dnsConfigWords(s.DNSConfig)
	}},
	{"template.serviceAccountName", func(s corev1.PodSpec) string {
		return s.ServiceAccountName
	}},
	{"template.nodeSelector", func(s corev1.PodSpec) string {
		return labelWords(s.NodeSelector)
	}},
	{"template.hostNetwork", func(s corev1.PodSpec) string {
		if s.HostNetwork {
			return "true"
		}
		return ""
	}},
	{"template.priorityClassName", func(s corev1.PodSpec) string {
		return s.PriorityClassName
	}},
}

// TemplateDNSConfig is the change path of a pod template's own
// resolver settings.
const TemplateDNSConfig = "template.dnsConfig"

// podSettingChanges are the pod settings that differ between two
// templates.
func podSettingChanges(
	before, after *corev1.PodTemplateSpec,
) []inventory.FieldChange {
	var fields []inventory.FieldChange
	for _, setting := range podSettings {
		was, is := setting.words(before.Spec), setting.words(after.Spec)
		if was != is {
			fields = append(fields, inventory.FieldChange{
				Path: setting.path, Before: was, After: is})
		}
	}
	return fields
}

// dnsConfigWords is "searches shop.svc.cluster.local, svc.cluster.local;
// nameservers 10.96.0.10".
func dnsConfigWords(c *corev1.PodDNSConfig) string {
	if c == nil {
		return ""
	}
	var parts []string
	// The search domains first: a long value is cut at its end.
	if len(c.Searches) > 0 {
		parts = append(parts, "searches "+strings.Join(c.Searches, ", "))
	}
	if len(c.Nameservers) > 0 {
		parts = append(parts, "nameservers "+
			strings.Join(c.Nameservers, ", "))
	}
	for _, option := range c.Options {
		words := option.Name
		if option.Value != nil {
			words += " " + *option.Value
		}
		parts = append(parts, words)
	}
	return strings.Join(parts, "; ")
}

func labelWords(labels map[string]string) string {
	out := make([]string, 0, len(labels))
	for key, value := range labels {
		out = append(out, key+"="+value)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

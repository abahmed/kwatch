package kube

import (
	"sort"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrServiceSettings lists the environment variables of a pod that hold
// the address of an in-cluster Service, as sorted
// "NAME=namespace/service:port" entries joined by commas. The values are
// those AttrServiceCalls reads; this keeps which setting holds each.
const AttrServiceSettings = "calls.settings"

// ServiceSetting is one environment variable that names a Service.
type ServiceSetting struct {
	Name string
	ServiceRef
}

// setServiceSettings sets AttrServiceSettings on attrs for the pod.
func setServiceSettings(
	attrs map[string]inventory.Value, pod *corev1.Pod,
) {
	seen := map[string]bool{}
	var out []string
	forEachContainer(pod, func(c corev1.Container, _ bool) {
		for _, env := range c.Env {
			if secretNamed(env.Name) || strings.ContainsAny(env.Name, "=,") {
				continue
			}
			call, ok := serviceCallIn(env.Name, env.Value, pod.Namespace)
			entry := env.Name + "=" + call.String()
			if ok && !seen[entry] {
				seen[entry] = true
				out = append(out, entry)
			}
		}
	})
	if len(out) == 0 {
		return
	}
	sort.Strings(out)
	attrs[AttrServiceSettings] = inventory.Text(strings.Join(
		out[:min(len(out), maxPodDependencies)], ","))
}

// ServiceSettings reads AttrServiceSettings back.
func ServiceSettings(pod inventory.Entity) []ServiceSetting {
	var out []ServiceSetting
	for _, entry := range strings.Split(entityText(pod,
		AttrServiceSettings), ",") {
		name, call, _ := strings.Cut(entry, "=")
		target, port, _ := strings.Cut(call, ":")
		ns, svc, ok := strings.Cut(target, "/")
		if !ok || !validServiceName(ns, svc) {
			continue
		}
		number, _ := strconv.Atoi(port)
		out = append(out, ServiceSetting{Name: name, ServiceRef: ServiceRef{
			Service: inventory.CoreID(KindService, ns, svc),
			Port:    number}})
	}
	return out
}

// ServicePortNumbers are the ports a Service publishes. ok is false when
// they say nothing about a call to it: a Service with no address of its
// own passes a call to its pods, and an ExternalName one to another host,
// on whatever port was asked.
func ServicePortNumbers(service inventory.Entity) (ports []int, ok bool) {
	headless, _ := service.Attribute(AttrHeadless)
	if yes, _ := headless.Value.AsBool(); yes ||
		entityText(service, AttrServiceType) == "ExternalName" {
		return nil, false
	}
	for _, entry := range strings.Split(entityText(service, AttrPorts),
		",") {
		number, _, _ := strings.Cut(entry, "/")
		if port, err := strconv.Atoi(number); err == nil {
			ports = append(ports, port)
		}
	}
	return ports, len(ports) > 0
}

package kube

import (
	"net"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrServiceCalls lists the in-cluster Services a pod is configured to
// call, as sorted "namespace/service:port" entries joined by commas (the
// ":port" is left out when the value names none). The port is what a
// NetworkPolicy check needs; the calls relation only keeps the Service.
const AttrServiceCalls = "calls.services"

// envHints are the words in an environment variable name that make a
// bare value such as "redis" an address rather than a mode or a flag.
// SERVICE is not one: SERVICE_NAME, DD_SERVICE and OTEL_SERVICE_NAME
// hold the pod's own name for its telemetry, not a Service it calls.
var envHints = []string{"HOST", "ADDR", "SERVER", "ENDPOINT", "URL", "URI",
	"DSN", "BROKER"}

// serviceCall is one in-cluster Service a pod's environment names.
type serviceCall struct {
	id   inventory.EntityID
	port string
}

func (c serviceCall) String() string {
	text := c.id.Namespace + "/" + c.id.Name
	if c.port != "" {
		text += ":" + c.port
	}
	return text
}

// podServiceCalls lists the in-cluster Services the pod's containers are
// configured to call, read from environment values: "redis:6379",
// "http://api.shop.svc:8080", or a bare "redis" in a variable named like
// REDIS_HOST, and from the addresses in their commands. Values from
// Secrets and ConfigMaps, and from variables named like a credential,
// are never read. The first maxPodDependencies by name are kept.
func podServiceCalls(pod *corev1.Pod) []serviceCall {
	seen := map[string]bool{}
	var out []serviceCall
	add := func(name, value string) {
		call, ok := serviceCallIn(name, value, pod.Namespace)
		if ok && !seen[call.String()] {
			seen[call.String()] = true
			out = append(out, call)
		}
	}
	forEachContainer(pod, func(c corev1.Container, _ bool) {
		for _, env := range c.Env {
			if !secretNamed(env.Name) {
				add(env.Name, env.Value)
			}
		}
		addCommandCalls(c, add)
		addProbeCalls(c, add)
	})
	sort.Slice(out, func(i, j int) bool {
		return out[i].String() < out[j].String()
	})
	if len(out) > maxPodDependencies {
		out = out[:maxPodDependencies]
	}
	return out
}

// addCommandCalls adds the addresses the container's command names. An
// exporter often gets its store as a plain argument.
func addCommandCalls(c corev1.Container, add func(name, value string)) {
	if storeExporter(c.Image) {
		for _, word := range slices.Concat(c.Command, c.Args) {
			addWord(word, add)
		}
		return
	}
	for _, address := range commandAddresses(c.Command, c.Args) {
		add("", address)
	}
}

// addProbeCalls adds the addresses the commands of the container's probes
// name: a pod is not ready while what they call is down.
func addProbeCalls(c corev1.Container, add func(name, value string)) {
	for _, probe := range []*corev1.Probe{c.StartupProbe,
		c.ReadinessProbe, c.LivenessProbe} {
		if probe == nil || probe.Exec == nil {
			continue
		}
		for _, address := range commandAddresses(probe.Exec.Command, nil) {
			add("", address)
		}
	}
}

// serviceCallIn reads the Service one environment value names.
func serviceCallIn(name, value, namespace string) (serviceCall, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.Contains(value, ",") {
		return serviceCall{}, false
	}
	host, port, bare := splitAddress(value)
	if host == "" || (bare && !hintedName(name)) {
		return serviceCall{}, false
	}
	ns, svc, ok := ClusterServiceName(host, namespace)
	if !ok {
		return serviceCall{}, false
	}
	return serviceCall{id: inventory.CoreID(KindService, ns, svc),
		port: port}, true
}

// splitAddress reads host and port from a URL or "host:port". bare
// reports a value that is only a host, with no scheme and no port.
func splitAddress(value string) (host, port string, bare bool) {
	if strings.Contains(value, "://") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Host == "" {
			return "", "", false
		}
		port = parsed.Port()
		if port == "" {
			port = defaultPorts[strings.ToLower(parsed.Scheme)]
		}
		return strings.ToLower(parsed.Hostname()), port, false
	}
	if match := hostPort.FindStringSubmatch(value); match != nil {
		return strings.ToLower(match[1]), match[2], false
	}
	if strings.ContainsAny(value, ":/@ ") {
		return "", "", false
	}
	return strings.ToLower(value), "", true
}

// hintedName reports a variable name that says its value is an
// address: one of its words is a hint, or a hint followed by NAME
// (REDIS_HOST, DB_HOSTNAME, BROKER), or, for a name of one word, the
// name holds a hint (REDISHOST). A bare word under a plural or longer
// word is not read: AWS_STS_REGIONAL_ENDPOINTS=regional, a mode an
// admission webhook injects into every pod, would otherwise blame a
// Service nothing calls. The trade-off: KAFKA_BROKERS=kafka, a single
// bare name under a plural, is not read either (with a port it is).
func hintedName(name string) bool {
	words := strings.FieldsFunc(strings.ToUpper(name), func(r rune) bool {
		return r == '_' || r == '-' || r == '.'
	})
	for _, hint := range envHints {
		if len(words) == 1 && strings.Contains(words[0], hint) {
			return true
		}
		for _, word := range words {
			if word == hint || word == hint+"NAME" {
				return true
			}
		}
	}
	return false
}

// ClusterServiceName reads a host as an in-cluster Service name: "svc",
// "svc.ns", "svc.ns.svc" or "svc.ns.svc.<cluster domain>", or a pod of a
// StatefulSet by its stable name "pod.svc.ns.svc[...]". A bare name
// belongs to namespace. Whether the Service exists is for the caller to
// check. IP addresses and "localhost" are never Services, and neither
// is a word Kubernetes would refuse as a Service or namespace name
// ("owner=api", "a_b"): such a word is not an address at all.
func ClusterServiceName(host, namespace string) (ns, name string, ok bool) {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || host == "localhost" || net.ParseIP(host) != nil {
		return "", "", false
	}
	labels := strings.Split(host, ".")
	switch {
	case len(labels) == 1:
		ns, name = namespace, labels[0]
	case len(labels) == 2, len(labels) >= 3 && labels[2] == "svc":
		ns, name = labels[1], labels[0]
	case len(labels) >= 4 && labels[3] == "svc":
		// A pod's stable name "<pod>.<svc>.<ns>.svc": the Service that
		// governs it is the second label.
		ns, name = labels[2], labels[1]
	default:
		return "", "", false
	}
	return ns, name, validServiceName(ns, name)
}

// PodServiceName reads a host as a pod's stable name under the Service
// that governs it, in the short forms a client in the cluster may use:
// "<pod>.<svc>" in namespace, and "<pod>.<svc>.<ns>". ClusterServiceName
// reads "a.b" as Service a in namespace b and "a.b.c" as no Service at
// all; which reading holds depends on what exists, for the caller to
// check.
func PodServiceName(host, namespace string) (ns, name string, ok bool) {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if net.ParseIP(host) != nil {
		return "", "", false
	}
	labels := strings.Split(host, ".")
	switch len(labels) {
	case 2:
		ns, name = namespace, labels[1]
	case 3:
		ns, name = labels[2], labels[1]
	default:
		return "", "", false
	}
	return ns, name, len(validation.IsDNS1123Label(labels[0])) == 0 &&
		validServiceName(ns, name)
}

// validServiceName reports a name Kubernetes accepts for a Service in a
// namespace it accepts.
func validServiceName(namespace, name string) bool {
	return len(validation.IsDNS1035Label(name)) == 0 &&
		len(validation.IsDNS1123Label(namespace)) == 0
}

// serviceCallIDs are the Services of the calls, for the relation.
func serviceCallIDs(calls []serviceCall) []inventory.EntityID {
	out := make([]inventory.EntityID, 0, len(calls))
	for _, call := range calls {
		out = append(out, call.id)
	}
	return out
}

// serviceCallsText is the attribute value for the calls.
func serviceCallsText(calls []serviceCall) string {
	parts := make([]string, len(calls))
	for i, call := range calls {
		parts[i] = call.String()
	}
	return strings.Join(parts, ",")
}

// ServiceRef is an in-cluster Service a pod is configured to call.
type ServiceRef struct {
	Service inventory.EntityID
	// Port is the Service port the configuration names; 0 when none.
	Port int
}

// ServiceCalls reads the Services a pod entity is configured to call
// from its AttrServiceCalls attribute. An entry that is not a valid
// Service name is skipped, whatever wrote it.
func ServiceCalls(pod inventory.Entity) []ServiceRef {
	var out []ServiceRef
	for _, entry := range strings.Split(entityText(pod, AttrServiceCalls),
		",") {
		name, port, _ := strings.Cut(entry, ":")
		ns, svc, ok := strings.Cut(name, "/")
		if !ok || !validServiceName(ns, svc) {
			continue
		}
		number, _ := strconv.Atoi(port)
		out = append(out, ServiceRef{Service: inventory.CoreID(
			KindService, ns, svc), Port: number})
	}
	return out
}

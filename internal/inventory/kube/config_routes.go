package kube

import (
	"regexp"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A gateway run as a plain workload (nginx, HAProxy, Caddy, Spring Cloud
// Gateway) keeps its routes in a ConfigMap, where an Ingress would say the
// same in the API. The statements that send traffic somewhere are read
// from its files, and only the Service each names is kept.

// configRoutesAnnotation holds them on the cached copy of a ConfigMap, as
// configTargetsAnnotation does the dependency targets.
const configRoutesAnnotation = "kwatch.dev/routed-services"

// AttrConfigRoutes is the Services a ConfigMap's files route to, as sorted
// "FILE=[VARIABLE|]namespace/service" entries joined by commas. VARIABLE
// is the environment variable whose default the name is.
const AttrConfigRoutes = "config.routes"

// AttrAddressEnv is the names of the pod's environment variables that say
// they hold an address, sorted and joined by commas.
const AttrAddressEnv = "env.addresses"

const (
	// maxRouteFile bounds the files read, maxConfigRoutes the routes kept.
	maxRouteFile    = 256 << 10
	maxConfigRoutes = 100
)

// routeSyntax is how one gateway writes a route: files with marker hold
// its routes, and the first group of target is where one leads.
type routeSyntax struct {
	marker, target *regexp.Regexp
}

var routeSyntaxes = []routeSyntax{
	{ // nginx
		regexp.MustCompile(`(?m)^\s*(?:proxy|grpc)_pass\s`),
		regexp.MustCompile(`(?m)^\s*(?:proxy|grpc)_pass\s+` +
			`(?:https?|grpcs?)://([^\s;/]+)`)},
	{ // nginx upstream blocks
		regexp.MustCompile(`(?m)^\s*upstream\s+\S+\s*\{`),
		regexp.MustCompile(`(?m)^\s*server\s+([\w.-]+(?::\d+)?)[^{\n]*;`)},
	{ // HAProxy
		regexp.MustCompile(`(?m)^\s*(?:backend|listen)\s+\S+\s*$`),
		regexp.MustCompile(`(?m)^\s*server\s+\S+\s+([\w.-]+:\d+)`)},
	{ // Caddy
		regexp.MustCompile(`(?m)^\s*reverse_proxy\s`),
		regexp.MustCompile(`(?m)^\s*reverse_proxy\s+(?:/\S*\s+)?` +
			`(?:https?://|h2c://)?([\w.-]+:\d+)`)},
	{ // Spring Cloud Gateway
		regexp.MustCompile(`(?m)^\s*(?:-\s+)?predicates:|` +
			`routes\[\d+\]\.predicates`),
		regexp.MustCompile(`(?m)^\s*(?:-\s+)?(?:\S*routes\[\d+\]\.)?` +
			`uri\s*[:=]\s*["']?(?:lb|https?)://(\$\{[\w.]+:[^}]+\}|` +
			`[^\s"'/]+)`)},
}

var (
	// upstreamName is a name nginx resolves in the file itself.
	upstreamName = regexp.MustCompile(`(?m)^\s*upstream\s+(\S+)\s*\{`)
	// defaulted is a Spring placeholder with a default.
	defaulted = regexp.MustCompile(`^\$\{([\w.]+):([^}]+)\}$`)
)

// configMapRoutes reads the entries of AttrConfigRoutes.
func configMapRoutes(cm *corev1.ConfigMap) []string {
	seen := map[string]bool{}
	for file, text := range cm.Data {
		if secretNamed(file) || strings.ContainsAny(file, "=,|") ||
			len(text) > maxRouteFile {
			continue
		}
		for _, route := range routesIn(text, cm.Namespace) {
			seen[file+"="+route] = true
		}
	}
	out := make([]string, 0, len(seen))
	for entry := range seen {
		out = append(out, entry)
	}
	sort.Strings(out)
	return out[:min(len(out), maxConfigRoutes)]
}

// routesIn is the Services the routes of one file name.
func routesIn(text, namespace string) []string {
	local := map[string]bool{}
	for _, m := range upstreamName.FindAllStringSubmatch(text, -1) {
		local[m[1]] = true
	}
	var out []string
	for _, syntax := range routeSyntaxes {
		if !syntax.marker.MatchString(text) {
			continue
		}
		for _, m := range syntax.target.FindAllStringSubmatch(text, -1) {
			if local[m[1]] || strings.Contains(m[1], "@") {
				continue
			}
			if entry, ok := routeEntry(m[1], namespace); ok {
				out = append(out, entry)
			}
		}
	}
	return out
}

// routeEntry is the entry of a route's target, with the variable that may
// replace it, when it names a Service.
func routeEntry(target, namespace string) (string, bool) {
	variable, host := "", target
	if d := defaulted.FindStringSubmatch(host); d != nil {
		variable, host = d[1]+"|", d[2]
	}
	host, _, _ = strings.Cut(host, ":")
	ns, name, ok := ClusterServiceName(host, namespace)
	return variable + ns + "/" + name, ok
}

// addressEnv is the value of AttrAddressEnv.
func addressEnv(pod *corev1.Pod) string {
	seen := map[string]bool{}
	var names []string
	forEachContainer(pod, func(c corev1.Container, _ bool) {
		for _, env := range c.Env {
			if hintedName(env.Name) && !seen[env.Name] {
				seen[env.Name] = true
				names = append(names, env.Name)
			}
		}
	})
	sort.Strings(names)
	return strings.Join(names, ",")
}

// ConfigRoute is a route to a Service in a file of a ConfigMap that a
// running workload reads.
type ConfigRoute struct {
	ConfigMap inventory.EntityID
	File      string
	Reader    inventory.EntityID
}

// ConfigRoutesTo lists them for one Service, at most one per ConfigMap.
func ConfigRoutesTo(
	r inventory.Reader, service inventory.EntityID,
) []ConfigRoute {
	var out []ConfigRoute
	want := service.Namespace + "/" + service.Name
	for _, id := range r.Entities(KindConfigMap) {
		cm, ok := r.Entity(id)
		if !ok {
			continue
		}
		for _, entry := range strings.Split(
			entityText(cm, AttrConfigRoutes), ",") {
			file, route, _ := strings.Cut(entry, "=")
			variable, target, isDefault := strings.Cut(route, "|")
			if !isDefault {
				variable, target = "", route
			}
			if target != want {
				continue
			}
			if reader, ok := routeReader(r, id, variable); ok {
				out = append(out, ConfigRoute{id, file, reader})
				break
			}
		}
	}
	return out
}

// routeReader is the workload of a running pod that reads the ConfigMap
// and does not set variable, whose default the route is, itself.
func routeReader(
	r inventory.Reader, cm inventory.EntityID, variable string,
) (inventory.EntityID, bool) {
	for _, id := range r.Related(cm, inventory.References,
		inventory.Incoming) {
		pod, ok := r.Entity(id)
		if ok && id.Kind == KindPod &&
			entityText(pod, AttrPhase) == "Running" &&
			!setsVariable(r, pod, variable) {
			return inventory.TopOwner(r, id), true
		}
	}
	return inventory.EntityID{}, false
}

// setsVariable reports a pod whose environment may set the variable: in
// its spec, or from any ConfigMap or Secret it reads. A name that does
// not say it holds an address is not kept, so it may be set too.
func setsVariable(
	r inventory.Reader, pod inventory.Entity, variable string,
) bool {
	if variable == "" {
		return false
	}
	if !hintedName(variable) ||
		inList(entityText(pod, AttrAddressEnv), variable) {
		return true
	}
	for _, id := range r.Related(pod.ID, inventory.References,
		inventory.Outgoing) {
		source, ok := r.Entity(id)
		if ok && inList(entityText(source, AttrKeys), variable) {
			return true
		}
	}
	return false
}

func inList(list, name string) bool {
	return strings.Contains(","+list+",", ","+name+",")
}

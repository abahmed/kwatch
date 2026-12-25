package kube

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Routes of a gateway file usually carry the name of the Service they lead
// to: route "order" leads to Service "shop-order-svc", route "cart" to
// "shop-cart-svc". When all the others do and one leads to a neighbour's
// Service instead, while nothing in the file leads to its own, that route
// is crossed: every request gets an answer, from the wrong program.

// configMisroutesAnnotation holds them on the cached copy of a ConfigMap.
const configMisroutesAnnotation = "kwatch.dev/crossed-routes"

// AttrConfigMisroutes is the crossed routes of a ConfigMap's files, as
// sorted "FILE=route|[VARIABLE]|target|own|[shared]" entries joined by
// commas. Target is a Service's namespace/name, own the one the name asks
// for; shared says that target is another route's own.
const AttrConfigMisroutes = "config.misroutes"

// minNamedRoutes is how many other routes of a file must follow its naming
// before one that does not is judged by it.
const minNamedRoutes = 4

// namedRoute is a route with its own name and the Service it leads to.
type namedRoute struct{ name, variable, target string }

// namedRoutes match a route's name and its target, by syntax.
var namedRoutes = []*regexp.Regexp{
	// Spring Cloud Gateway: a route's id, then its uri.
	regexp.MustCompile(`(?m)^\s*-\s+id:\s*["']?([\w-]+)["']?\s*\n` +
		`\s*uri:\s*["']?(?:lb|https?)://(\$\{[\w.]+:[^}]+\}|[^\s"'/]+)`),
	// nginx: the last part of a location, then what it passes to.
	regexp.MustCompile(`(?m)^\s*location\s+(?:=\s+|\^~\s+)?` +
		`(?:/[\w-]+)*/([\w-]+)/?\s*\{[^{}]*?\s(?:proxy|grpc)_pass\s+` +
		`(?:https?|grpcs?)://([^\s;/]+)`),
}

// configMapMisroutes reads the entries of AttrConfigMisroutes.
func configMapMisroutes(cm *corev1.ConfigMap) []string {
	var out []string
	for file, text := range cm.Data {
		if secretNamed(file) || strings.ContainsAny(file, "=,|") ||
			len(text) > maxRouteFile {
			continue
		}
		for _, syntax := range namedRoutes {
			for _, r := range crossed(routesNamed(syntax, text,
				cm.Namespace)) {
				out = append(out, file+"="+r)
			}
		}
	}
	sort.Strings(out)
	return out
}

func routesNamed(
	syntax *regexp.Regexp, text, namespace string,
) []namedRoute {
	var out []namedRoute
	for _, m := range syntax.FindAllStringSubmatch(text, -1) {
		entry, ok := routeEntry(m[2], namespace)
		if !ok {
			continue
		}
		variable, target, set := strings.Cut(entry, "|")
		if !set {
			variable, target = "", entry
		}
		out = append(out, namedRoute{m[1], variable, target})
	}
	return out
}

// crossed lists the few routes that break the naming the others keep and
// whose own Service no route leads to.
func crossed(routes []namedRoute) []string {
	before, after, followers := commonNaming(routes)
	if followers < minNamedRoutes {
		return nil
	}
	own := func(r namedRoute) string { return before + r.name + after }
	var out []string
	for _, r := range routes {
		if slices.ContainsFunc(routes, func(o namedRoute) bool {
			return o.target == own(r)
		}) {
			continue
		}
		shared := ""
		if slices.ContainsFunc(routes, func(o namedRoute) bool {
			return own(o) == r.target
		}) {
			shared = "shared"
		}
		out = append(out, strings.Join([]string{r.name, r.variable,
			r.target, own(r), shared}, "|"))
	}
	if len(out)*minNamedRoutes > followers {
		return nil
	}
	return out
}

// commonNaming is what most routes add before and after their name to get
// the Service they lead to, and how many do.
func commonNaming(routes []namedRoute) (before, after string, count int) {
	seen := map[[2]string]int{}
	for _, r := range routes {
		at := strings.Index(r.target, r.name)
		if at < 0 {
			continue
		}
		naming := [2]string{r.target[:at], r.target[at+len(r.name):]}
		seen[naming]++
		if n := seen[naming]; n > count {
			before, after, count = naming[0], naming[1], n
		}
	}
	return before, after, count
}

// CrossedRoute is a route of a file a pod reads that leads to another
// route's Service, or to none, while its own Service gets no route.
type CrossedRoute struct {
	Name        string
	ConfigMap   inventory.EntityID
	Target, Own inventory.EntityID
}

// CrossedRoutes lists those of the files a pod reads. Both facts are
// needed: a route to a further Service that exists may be a new version.
func CrossedRoutes(
	r inventory.Reader, pod inventory.Entity,
) []CrossedRoute {
	var out []CrossedRoute
	for _, id := range r.Related(pod.ID, inventory.References,
		inventory.Outgoing) {
		cm, ok := r.Entity(id)
		if !ok || id.Kind != KindConfigMap ||
			entityText(cm, AttrConfigMisroutes) == "" {
			continue
		}
		for _, entry := range strings.Split(
			entityText(cm, AttrConfigMisroutes), ",") {
			_, route, _ := strings.Cut(entry, "=")
			part := strings.Split(route, "|")
			if len(part) != 5 || setsVariable(r, pod, part[1]) {
				continue
			}
			c := CrossedRoute{Name: part[0], ConfigMap: id,
				Target: serviceNamed(part[2]), Own: serviceNamed(part[3])}
			if r.Exists(c.Own) &&
				(part[4] != "" || !r.Exists(c.Target)) {
				out = append(out, c)
			}
		}
	}
	return out
}

// serviceNamed is the Service of a "namespace/name".
func serviceNamed(text string) inventory.EntityID {
	namespace, name, _ := strings.Cut(text, "/")
	return inventory.CoreID(KindService, namespace, name)
}

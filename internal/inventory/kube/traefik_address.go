package kube

import (
	"regexp"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

// KindIngressRoute is the Traefik IngressRoute, watched when installed.
const KindIngressRoute inventory.Kind = "ingressroute"

// traefikGroups are the API groups of Traefik's IngressRoute.
var traefikGroups = []string{"traefik.io", "traefik.containo.us"}

var (
	// traefikHosts matches Host(`a`, `b`); HostRegexp and HostSNI do not
	// match, they name no host a link can open.
	traefikHosts = regexp.MustCompile(`(?:^|[^!\w])Host\(([^)]*)\)`)
	// traefikQuoted is one backtick-quoted value.
	traefikQuoted = regexp.MustCompile("`([^`]+)`")
	// traefikPrefix matches PathPrefix(`/x`), the prefix a link opens
	// pages below. An exact Path other than "/" is left out, as for an
	// Ingress.
	traefikPrefix = regexp.MustCompile("\\bPathPrefix\\(\\s*`([^`]+)`")
)

// maxTraefikAlternatives bounds the "||" alternatives read from a rule.
const maxTraefikAlternatives = 8

// maxTraefikLines bounds the address lines read from one IngressRoute.
const maxTraefikLines = 64

// ingressRouteAddresses lists the host and path prefix of each route
// of an IngressRoute that has a Host in its match rule, with the first
// Service it sends traffic to. A route with no host, or whose Service is
// of another provider or another kind, has no address to name.
func ingressRouteAddresses(u *unstructured.Unstructured) []string {
	routes := nestedList(u.Object, []string{"spec", "routes"})
	scheme := ""
	// Any tls block serves https: a secretName, a certResolver, a store
	// or the empty tls: {} that uses the default certificate.
	if _, tls, _ := unstructured.NestedFieldNoCopy(
		u.Object, "spec", "tls"); tls {
		scheme = "https"
	}
	var lines []string
	for _, route := range routes {
		m, _ := route.(map[string]any)
		match, _ := m["match"].(string)
		service := traefikService(m)
		if service == "" {
			continue
		}
		for _, alt := range traefikAlternatives(match) {
			for _, host := range alt.hosts {
				if len(lines) == maxTraefikLines {
					return lines
				}
				lines = append(lines, addressLine(scheme, host,
					alt.path, service, ""))
			}
		}
	}
	return lines
}

// traefikService is the name of the first plain Service a route lists.
func traefikService(route map[string]any) string {
	for _, ref := range nestedList(route, []string{"services"}) {
		m, _ := ref.(map[string]any)
		name, _ := m["name"].(string)
		kind, _ := m["kind"].(string)
		if name != "" && (kind == "" || kind == "Service") &&
			!strings.Contains(name, "@") {
			return name
		}
	}
	return ""
}

// traefikAlternative is one "||" branch of a match rule.
type traefikAlternative struct {
	hosts []string
	path  string
}

// traefikAlternatives reads the hosts and the path prefix of each "||"
// branch of a match rule. A branch with no Host is left out.
func traefikAlternatives(match string) []traefikAlternative {
	var out []traefikAlternative
	for i, branch := range strings.Split(match, "||") {
		if i == maxTraefikAlternatives {
			break
		}
		alt := traefikAlternative{}
		for _, h := range traefikHosts.FindAllStringSubmatch(branch, -1) {
			alt.hosts = append(alt.hosts, quotedValues(h[1])...)
		}
		if p := traefikPrefix.FindStringSubmatch(branch); p != nil {
			alt.path = p[1]
		}
		if len(alt.hosts) > 0 {
			out = append(out, alt)
		}
	}
	return out
}

// quotedValues are the backtick-quoted values of text.
func quotedValues(text string) []string {
	var out []string
	for _, q := range traefikQuoted.FindAllStringSubmatch(text, -1) {
		out = append(out, q[1])
	}
	return out
}

func isTraefikGroup(group string) bool {
	for _, g := range traefikGroups {
		if group == g {
			return true
		}
	}
	return false
}

package kube

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// ToolResources are the resources of the tools' kinds kwatch reads, for
// the read-only list/watch grant of the default role. A tool that makes
// one kind per template (Gatekeeper constraints) has kinds no static
// role can name; they are read with the chart's rbac.mode=full.
func ToolResources() []Resource {
	var out []Resource
	for _, tool := range Tools {
		for _, gk := range toolGroupKinds(tool) {
			r := Resource{Group: gk.group, Name: pluralOf(gk.kind)}
			if gk.kind != "" && !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	return out
}

// groupKind is one kind of an API group.
type groupKind struct {
	group string
	kind  inventory.Kind
}

// toolGroupKinds are the kinds a tool's data reads, each with its group:
// its own kinds, the kinds its objects use (an Issuer), and the kinds
// its refusals name.
func toolGroupKinds(tool Tool) []groupKind {
	var out []groupKind
	for _, kind := range toolKinds(tool) {
		out = append(out, groupKind{tool.Group, kind})
	}
	for _, use := range tool.Uses {
		for _, kind := range use.Targets {
			out = append(out, groupKind{use.GroupOf(tool), kind})
		}
	}
	for _, r := range tool.Refusals {
		for _, kind := range r.Kinds {
			out = append(out, groupKind{r.Group, kind})
		}
	}
	return out
}

// toolKinds are the kinds of a tool's own group that its data reads.
func toolKinds(tool Tool) []inventory.Kind {
	var out []inventory.Kind
	for _, p := range tool.Products {
		if !p.Anywhere {
			out = append(out, p.Kind)
		}
	}
	for _, d := range tool.Deploys {
		out = append(out, d.Kind)
	}
	for _, r := range tool.Routes {
		out = append(out, r.Kind)
	}
	for _, r := range tool.Repos {
		out = append(out, r.Kind)
	}
	for _, r := range tool.Refusals {
		out = append(out, r.KindsFrom)
	}
	for _, h := range tool.Health {
		out = append(out, h.Kind)
	}
	out = append(out, tool.Reports...)
	for _, u := range tool.Uses {
		out = append(out, u.Kind)
	}
	for _, t := range tool.Targets {
		out = append(out, t.Kinds...)
	}
	for _, c := range tool.CSIRefs {
		out = append(out, c.Kind)
	}
	return out
}

// irregularPlurals are the kinds whose CRD sets a plural the rule of
// pluralOf does not make: Chaos Mesh's kinds are their own plurals.
var irregularPlurals = map[inventory.Kind]string{
	"podchaos": "podchaos", "networkchaos": "networkchaos",
	"stresschaos": "stresschaos", "iochaos": "iochaos",
	"httpchaos": "httpchaos", "timechaos": "timechaos",
	"kernelchaos": "kernelchaos", "jvmchaos": "jvmchaos",
	"blockchaos":       "blockchaos",
	"mongodbcommunity": "mongodbcommunity",
}

// pluralOf is the resource name of a lower-case kind, by the rule the
// API server uses for kinds that set no irregular plural.
func pluralOf(kind inventory.Kind) string {
	if plural, ok := irregularPlurals[kind]; ok {
		return plural
	}
	k := string(kind)
	switch {
	case strings.HasSuffix(k, "y") && len(k) > 1 &&
		!strings.ContainsRune("aeiou", rune(k[len(k)-2])):
		return strings.TrimSuffix(k, "y") + "ies"
	case strings.HasSuffix(k, "s"), strings.HasSuffix(k, "x"),
		strings.HasSuffix(k, "ch"), strings.HasSuffix(k, "sh"):
		return k + "es"
	}
	return k + "s"
}

package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const intro = `# Kubernetes coverage

This page is generated from code by ` + "`go run ./cmd/coveragedocs`" + `;
do not edit it by hand. It lists which Kubernetes resources kwatch watches
and how, and which failure modes the detectors can raise. For how findings
become incidents, see [architecture](./architecture.md).
`

func render(root string) ([]byte, error) {
	usage, err := scanDetectors(root)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString(intro)
	b.WriteString("\n## Resources\n\n")
	b.WriteString("Watch modes: `full` keeps the whole object, `hashed` " +
		"keeps a content hash, `status` keeps status only, `metadata` " +
		"keeps metadata only, `excluded` is not watched.\n\n")
	b.WriteString("| Kind | Group | Watch mode |\n|:--|:--|:--|\n")
	for _, e := range sortedCatalog() {
		group := e.Group
		if group == "" {
			group = "core"
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", e.Kind, group, e.Mode)
	}
	b.WriteString("\nHelm's release Secrets (type `helm.sh/release.v1`) " +
		"are left out of the Secret watch and watched for their labels " +
		"only (`metadata`), never their payload; with `watch.secrets: " +
		"false` they are not watched either.\n")
	renderTools(&b)
	b.WriteString("\n## Failure modes\n\n")
	b.WriteString("Health is taken from the severity each detector " +
		"assigns: warning is degraded, critical is failing; `varies` " +
		"means the severity depends on the observation.\n\n")
	b.WriteString("| Mode | Health | Reasons | Detectors |\n")
	b.WriteString("|:--|:--|:--|:--|\n")
	for _, m := range detection.Modes() {
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", m.Mode,
			usage.health(m.Reasons), codeList(m.Reasons),
			codeList(usage.detectors(m.Reasons)))
	}
	b.WriteString(restartNote)
	return []byte(b.String()), nil
}

// restartNote says how restarts that Kubernetes makes on purpose are
// read.
const restartNote = "\nRestarts Kubernetes makes on purpose are not " +
	"crashes. A native sidecar (an init container with `restartPolicy: " +
	"Always`) is reported as a sidecar, never as a pod stuck in init, " +
	"and while it runs within its startup probe's budget its Pending " +
	"pod is starting. An exit that a container's own restart rule " +
	"(`restartPolicyRules`, operator `In`) restarts is no crash loop " +
	"unless the container keeps ending that way within seconds of each " +
	"start. A crash loop is judged by the container's own run lengths, " +
	"not a fixed back-off, so a kubelet with a short " +
	"`crashLoopBackOff.maxContainerRestartPeriod` reads the same.\n"

func sortedCatalog() []kube.CoverageEntry {
	entries := kube.CoverageCatalog()
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Group < b.Group
	})
	return entries
}

func codeList(items []string) string {
	if len(items) == 0 {
		return "-"
	}
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "`" + item + "`"
	}
	return strings.Join(quoted, ", ")
}

// toolsIntro says what the tools table is.
const toolsIntro = "\n## Tools\n\nkwatch reads these tools when " +
	"they are installed, as evidence for its own incidents; a tool's " +
	"object also alerts when it reports that it fails. `/health` " +
	"lists the installed ones under " +
	"`coverage.tools` as `read`, or `not_readable` when kwatch's role " +
	"cannot list their kinds. The default role grants read-only " +
	"list/watch on the kinds below; `rbac.tools=false` leaves them " +
	"out. Gatekeeper constraints have a kind per template, which no " +
	"fixed role can name: they are read with `rbac.mode=full`. A " +
	"metrics or log backend kwatch found but may not read without " +
	"credentials is listed as `needs_config` (see `observability` in " +
	"the configuration).\n\n"

// columnsNote says how any other operator's health is read.
const columnsNote = "\nAny other custom resource is read too when its " +
	"CRD declares a printer column named Status, State, Phase, Health " +
	"or Ready that points under `.status`: a value of Failed, Failure, " +
	"Error, Errored, Degraded, Invalid, CrashLoopBackOff, Unhealthy, " +
	"red or HEALTH_ERR counts as not ready, with the sibling Message " +
	"or Reason column as the explanation. A kind that reports a Ready " +
	"condition, or has an entry above, is read from that instead.\n"

// renderTools writes the tools table from kube.Tools.
func renderTools(b *strings.Builder) {
	b.WriteString(toolsIntro)
	b.WriteString("| Tool | API group | What kwatch reads |\n|:--|:--|:--|\n")
	tools := append([]kube.Tool(nil), kube.Tools...)
	sort.Slice(tools, func(i, j int) bool {
		return strings.ToLower(tools[i].Name) <
			strings.ToLower(tools[j].Name)
	})
	for _, t := range tools {
		fmt.Fprintf(b, "| %s | %s | %s |\n", t.Name, t.Group,
			strings.Join(toolReads(t), "; "))
	}
	b.WriteString(columnsNote)
}

// toolReads describes what kwatch reads from a tool, one item per facet.
func toolReads(t kube.Tool) []string {
	var out []string
	for _, p := range t.Products {
		made := string(p.Makes)
		if made == "" {
			made = "secret or configmap"
		}
		if p.Anywhere {
			out = append(out, fmt.Sprintf("the %s each object of any "+
				"group that names one in spec.%s makes", made,
				strings.Join(p.Name[:len(p.Name)-1], ".")))
			continue
		}
		out = append(out, fmt.Sprintf("the %s each %s makes", made,
			p.Kind))
	}
	for _, g := range t.Targets {
		out = append(out, fmt.Sprintf("the %ss each %s acts on",
			g.On, g.Words))
	}
	for _, l := range t.Managed {
		out = append(out, fmt.Sprintf("the workloads each %s manages",
			l.Kind))
	}
	for _, r := range t.Installs {
		out = append(out, fmt.Sprintf("the Helm release each %s installs",
			r.Kind))
	}
	for _, u := range t.Uses {
		if u.Kind == "helmrelease" && u.Name[0] == "chart" {
			out = append(out, "the source each helmrelease reads")
		}
	}
	for _, c := range t.CSIRefs {
		out = append(out, fmt.Sprintf("the %s each pod volume names",
			c.Kind))
	}
	for _, d := range t.Deploys {
		what := "commits"
		if d.Kind == "helmrelease" {
			what = "chart versions"
		}
		out = append(out, fmt.Sprintf("the %s each %s deployed",
			what, d.Kind))
	}
	for _, r := range t.Routes {
		out = append(out, fmt.Sprintf("the services each %s routes to",
			r.Kind))
	}
	for _, r := range t.Repos {
		out = append(out, fmt.Sprintf("the repository each %s names",
			r.Kind))
	}
	seen := map[string]bool{}
	for _, h := range t.Health {
		if seen[string(h.Kind)] {
			continue
		}
		seen[string(h.Kind)] = true
		out = append(out, fmt.Sprintf("whether each %s is failing", h.Kind))
	}
	for _, kind := range t.Reports {
		out = append(out, fmt.Sprintf("whether each %s is failing", kind))
	}
	if len(t.Refusals) > 0 {
		out = append(out, "the policy its refusals name")
	}
	return out
}

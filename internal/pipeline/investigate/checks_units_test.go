package investigate

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

// factsOf maps the facts of the sections of check by label.
func factsOf(r Result, check string) map[string]string {
	out := map[string]string{}
	for _, sec := range sectionsOf(r, check) {
		for _, f := range sec.Facts {
			out[f.Label] = f.Value
		}
	}
	return out
}

// kube stores limits and requests as numbers, bytes and millicores
// (inventory/kube/container.go): the report shows them in the units
// people read (before: "limit 536870912", "CPU limit = 500").
func TestReportShowsResourcesInUnits(t *testing.T) {
	model := testModel(t,
		observed(crashPod, nil),
		observed(crashContainer, map[string]inventory.Value{
			kube.AttrMemoryLimit:   num(512 << 20),
			kube.AttrMemoryReq:     num(256 << 20),
			kube.AttrMemoryWorking: num(450 << 20),
			kube.AttrCPULimit:      num(500),
			kube.AttrCPUReq:        num(250),
			kube.AttrCPUUsageMilli: num(230),
		}),
		related(crashContainer, inventory.PartOf, crashPod))
	p := incidentOf(crashContainer, finding(crashContainer, "OOMKilled"))
	_, r := planAndRun(t, Sources{Model: model}, p)
	want := map[string]map[string]string{
		incident.CheckUsage: {
			"app: memory":         "450 MiB (limit 512 MiB)",
			"app: CPU":            "230m CPU (limit 500m CPU)",
			"app: memory request": "256 MiB",
			"app: memory limit":   "512 MiB",
		},
		incident.CheckPodState: {
			"app: Memory request": "256 MiB",
			"app: Memory limit":   "512 MiB",
			"app: CPU request":    "250m CPU",
			"app: CPU limit":      "500m CPU",
		},
	}
	for check, facts := range want {
		got := factsOf(r, check)
		for label, value := range facts {
			if got[label] != value {
				t.Errorf("%s %q = %q, want %q", check, label, got[label],
					value)
			}
		}
	}
}

// The metrics backend's working set names the limit in the same units
// (before: "limit 536870912").
func TestMetricsMemoryShowsTheLimitInUnits(t *testing.T) {
	q := &queries{reply: []observe.Series{
		series("app", mib(100), mib(300), mib(500))}}
	model := testModel(t, observed(shopCtr, map[string]inventory.Value{
		kube.AttrMemoryLimit: num(512 << 20)}))
	_, r := planAndRun(t, Sources{Model: model, Metrics: q.run},
		oomIncident())
	got := factsOf(r, incident.CheckMetricsMemory)["app: working set"]
	if !strings.Contains(got, "limit 512 MiB") {
		t.Fatalf("working set = %q, want the limit in MiB", got)
	}
}

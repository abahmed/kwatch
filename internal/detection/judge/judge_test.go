package judge

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// container builds a container entity from attribute values.
func container(attrs map[string]inventory.Value) inventory.Entity {
	e := inventory.Entity{
		ID:         kube.ContainerID("shop", "service-a-1", "app"),
		Attributes: map[string]inventory.Attribute{},
	}
	for name, v := range attrs {
		e.Attributes[name] = inventory.Attribute{Value: v}
	}
	return e
}

// lastRun is a container whose last run ended with code and reason;
// a nil code leaves the code out.
func lastRun(code *inventory.Value, reason string) inventory.Entity {
	attrs := map[string]inventory.Value{}
	if code != nil {
		attrs[kube.AttrLastExitCode] = *code
	}
	if reason != "" {
		attrs[kube.AttrLastReason] = inventory.Text(reason)
	}
	return container(attrs)
}

func num(n float64) *inventory.Value {
	v := inventory.Number(n)
	return &v
}

func txt(s string) *inventory.Value {
	v := inventory.Text(s)
	return &v
}

// exitCases pin how each copy judged a last run before they were
// replaced. errorExit was incident/crash_backoff.go crashed,
// pipeline/investigate/crash.go errorExit (the code part),
// explain/missing_service_configured.go crashedWithError and
// detectors/container_crashloop_run.go (the code part); cleanExit
// was pipeline/gap_report.go cleanExit; crashExit was
// detection/detectors/probe_result.go crashedByItself (the code part).
// The copies agree on every case.
var exitCases = []struct {
	name                          string
	code                          *inventory.Value
	reason                        string
	errorExit, cleanExit, crashed bool
}{
	{"no code", nil, "", false, false, false},
	{"no code, Completed", nil, "Completed", false, true, false},
	{"code 0", num(0), "Completed", false, true, false},
	{"code 0, other reason", num(0), "Error", false, true, false},
	{"code 1", num(1), "Error", true, false, true},
	{"code 2, Completed", num(2), "Completed", true, true, true},
	{"SIGKILL", num(137), "Error", true, false, false},
	{"SIGTERM", num(143), "Error", true, false, false},
	{"memory kill", num(1), "OOMKilled", true, false, false},
	{"memory kill, upper", num(1), "OOMKILLED", true, false, false},
	{"code as text", txt("1"), "Error", false, false, false},
	{"zero as text", txt("0"), "", false, false, false},
	{"negative code", num(-1), "Error", true, false, true},
}

func TestErrorExit(t *testing.T) {
	for _, c := range exitCases {
		assert.Equal(t, c.errorExit, ErrorExit(lastRun(c.code, c.reason)),
			c.name)
	}
}

func TestCleanExit(t *testing.T) {
	for _, c := range exitCases {
		assert.Equal(t, c.cleanExit, CleanExit(lastRun(c.code, c.reason)),
			c.name)
	}
}

func TestCrashExit(t *testing.T) {
	for _, c := range exitCases {
		assert.Equal(t, c.crashed, CrashExit(lastRun(c.code, c.reason)),
			c.name)
	}
}

// TestMemoryLimit pins the copies. presence was detectors risk.go
// (read) and node_commitment.go (memoryLimitsOn): any number was a
// limit, 0 and below included. positive was container_node_oom.go,
// container_memory.go, explain/self_config.go hasMemoryLimit,
// explain/place_resources.go and detection/place_finding.go: only a
// number above 0 was a limit. The shared rule is positive: Kubernetes
// reads a zero quantity as unset, and the adapter never stores one.
func TestMemoryLimit(t *testing.T) {
	cases := []struct {
		name               string
		limit              *inventory.Value
		presence, positive bool
		want               float64
	}{
		{"none", nil, false, false, 0},
		{"zero", num(0), true, false, 0},
		{"negative", num(-1), true, false, 0},
		{"512Mi", num(512 << 20), true, true, 512 << 20},
		{"text", txt("512Mi"), false, false, 0},
	}
	for _, c := range cases {
		attrs := map[string]inventory.Value{}
		if c.limit != nil {
			attrs[kube.AttrMemoryLimit] = *c.limit
		}
		e := container(attrs)
		limit, ok := MemoryLimit(e)
		assert.Equal(t, c.positive, ok, c.name)
		assert.Equal(t, c.want, limit, c.name)
		assert.Equal(t, c.positive, HasMemoryLimit(e), c.name)
	}
}

// TestNoneReady pins incident/serving.go servingDown (Desired and Ready
// replicas) and dashboard/summary_what.go notServing (endpoints): both
// skipped a count of 0 wanted or more than 0 ready, so they agree.
func TestNoneReady(t *testing.T) {
	cases := []struct {
		ready, wanted float64
		want          bool
	}{
		{0, 3, true},
		{1, 3, false},
		{3, 3, false},
		{0, 0, false},
		{1, 0, false},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, NoneReady(c.ready, c.wanted), c)
		assert.Equal(t, c.want, NoneReady(int(c.ready), int(c.wanted)), c)
	}
}

// TestProvisionerDown pins notification/compose/provisioner.go, which
// cut the ending that detectors/storage_provisioner.go readyWords wrote.
func TestProvisionerDown(t *testing.T) {
	cases := []struct {
		evidence, workload string
		down               bool
	}{
		{"deployment kube-system/csi, no ready pods",
			"deployment kube-system/csi", true},
		{"deployment kube-system/csi, 2 ready",
			"deployment kube-system/csi, 2 ready", false},
		{"deployment kube-system/csi", "deployment kube-system/csi", false},
		{"none found", "none found", false},
		{"deployment a/x, no ready pods; deployment b/y, 1 ready",
			"deployment a/x, no ready pods; deployment b/y, 1 ready", false},
	}
	for _, c := range cases {
		workload, down := ProvisionerDown(c.evidence)
		assert.Equal(t, c.down, down, c.evidence)
		assert.Equal(t, c.workload, workload, c.evidence)
	}
}

// TestContainerName pins detection/place_finding.go containerPart
// (after the last slash, the whole name without one) and
// detectors/risk.go splitContainerName (after the first slash, ""
// without one). They differ only on names Kubernetes cannot have; the
// shared rule is containerPart's.
func TestContainerName(t *testing.T) {
	cases := []struct {
		name, part, split string
	}{
		{"service-a-1/app", "app", "app"},
		{"service-a-1/", "", ""},
		{"app", "app", ""},
		{"a/b/c", "c", "b/c"},
	}
	for _, c := range cases {
		assert.Equal(t, c.part, ContainerName(c.name), c.name)
	}
}

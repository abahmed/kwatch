package pipeline

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/scope"
)

// stillFailingLines runs a crash loop nobody fixes for a day and a
// half, with the scope production builds (IncidentScope, IncidentHold).
// Once people were told, the Deployment is put under maintenance when
// maintain is set. It returns the messages sent after the
// announcement, and whether there was one.
func stillFailingLines(t *testing.T, maintain bool) ([]string, bool) {
	t.Helper()
	start := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	var h *harness
	runtime := config.RuntimeConfigFor(config.DefaultConfig())
	sc, err := scope.New(runtime.Scope(), nil, true,
		func() time.Time { return h.now })
	if err != nil {
		t.Fatal(err)
	}
	h = newHarnessWith(t, start, func(d *Dependencies) {
		d.InScope = IncidentScope(d.Model, sc)
		d.HeldBy = IncidentHold(d.Model, sc)
	})
	h.add(kube.NodeSchema{}, node("n1", time.Time{}))
	d, rs := deployment("queue")
	d.Status.ReadyReplicas = *d.Spec.Replicas
	h.add(kube.DeploymentSchema(), d)
	h.add(kube.ReplicaSetSchema(), rs)
	healthy := pod("queue-a", rs.Name, "n1", true, h.now)
	h.add(kube.PodSchema{}, healthy)
	pods := kube.NewTranslator(kube.PodSchema{})
	h.engine.Submit(ctxBackground(), pods.Updated(healthy,
		crashingPod("queue-a", rs.Name, "n1", h.now), h.now)...)
	h.run(h.now.Add(10*time.Minute), 10*time.Second)
	told := len(h.messages)
	if maintain {
		held := d.DeepCopy()
		held.Annotations = map[string]string{maintenanceOn: "true"}
		tr := kube.NewTranslator(kube.DeploymentSchema()).WithMaintenance(
			kube.MaintenanceAnnotations{On: maintenanceOn})
		h.engine.Submit(ctxBackground(), tr.Updated(d, held, h.now)...)
	}
	h.run(h.now.Add(36*time.Hour), time.Minute)
	var later []string
	for _, m := range h.messages[told:] {
		later = append(later, strings.Join(m.Lines, " | "))
	}
	return later, told > 0
}

// maintenanceOn is the maintenance annotation of the default
// configuration.
const maintenanceOn = "kwatch.dev/maintenance"

// A maintenance window set after people were told quiets the digest's
// daily "still failing" line, as the scope production wires reads it:
// the verdict on the delivered announcement must not keep it.
func TestStillFailingLineQuietUnderMaintenance(t *testing.T) {
	lines, told := stillFailingLines(t, false)
	if !told {
		t.Fatal("the crash loop was never announced")
	}
	if !strings.Contains(strings.Join(lines, "\n"), "still failing") {
		t.Fatalf("no still-failing line without maintenance: %q", lines)
	}

	lines, _ = stillFailingLines(t, true)
	for _, line := range lines {
		if strings.Contains(line, "still failing") {
			t.Errorf("still-failing line under maintenance: %s", line)
		}
	}
}

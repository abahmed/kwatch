package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A workload whose crashing containers the last message told is no
// news when its own finding says again that its pods crash: the spread
// names only the workloads nobody was told about.
func TestSpreadLeavesOutWorkloadsRestatingToldCrashes(t *testing.T) {
	p := groupedOutage("n1")
	var events []incident.Event
	for _, app := range []string{"app-a", "app-b"} {
		crash := detection.Finding{
			Entity: inventory.CoreID(kube.KindContainer, "shop",
				app+"-7d9f-a/app"),
			Reason: reasons.CrashLoopBackOff, Mode: detection.ModeCrashLoop,
			Severity: detection.Critical, Since: at(1, 0),
			Summary: crashSummary}
		p.Members[crash.Key()] = crash
		events = append(events, joinedEvent(crash.Entity, crash.Summary))
	}
	told := len(events)
	for _, app := range []string{"app-a", "app-b", "app-c"} {
		crashing := detection.Finding{
			Entity: inventory.CoreID(kube.KindDeployment, "shop", app),
			Reason: "PodsCrashing", Severity: detection.Warning,
			Since:   at(5, 0),
			Summary: "Its pods are in CrashLoopBackOff"}
		p.Members[crashing.Key()] = crashing
		p.Impact = append(p.Impact, crashing.Entity)
		events = append(events, joinedEvent(crashing.Entity,
			crashing.Summary))
	}
	p.Timeline, p.Revision = events, 2
	p.Reported, p.ReportedKnown = told, true
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonMaterialChange}

	note := Writer{}.Write(d, at(6, 0)).Note

	assert.Contains(t, note, "app-c")
	assert.NotContains(t, note, "app-a", "its crash was told")
	assert.NotContains(t, note, "app-b", "its crash was told")
}

// The incident's own workload losing its last ready replica is news,
// even when the failure of its pod was told: availability changed.
func TestRootWorkloadLosingReplicasStaysNews(t *testing.T) {
	root := inventory.CoreID(kube.KindDeployment, "web", "api")
	probe := detection.Finding{
		Entity: inventory.CoreID(kube.KindContainer, "web",
			"api-7d9f-a/app"),
		Reason: "ReadinessProbeFailed", Mode: detection.ModeProbe,
		Severity: detection.Warning, Since: at(1, 0),
		Summary: "Container keeps failing its own readiness check " +
			"(HTTP 503) while it runs"}
	none := detection.Finding{Entity: root,
		Reason: "DeploymentUnavailable", Severity: detection.Critical,
		Since: at(5, 0), Summary: "0 of 1 replicas are ready"}
	p := incident.Incident{ID: "inc-1", Root: root, Tier: incident.Page,
		State: incident.Open, Opened: at(0, 0), Revision: 2,
		Members: members(probe, none),
		Timeline: []incident.Event{
			joinedEvent(probe.Entity, probe.Summary),
			joinedEvent(none.Entity, none.Summary)},
		Reported: 1, ReportedKnown: true}
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonMaterialChange}

	note := Writer{}.Write(d, at(6, 0)).Note

	assert.Contains(t, note, "no ready replicas", note)
}

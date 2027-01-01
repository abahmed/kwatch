package compose

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var (
	toldApp = inventory.CoreID(kube.KindContainer, "shop",
		"service-a-1/app")
	toldHPA = inventory.CoreID(kube.KindHPA, "shop", "service-a")
	toldDep = inventory.CoreID(kube.KindDeployment, "shop", "service-a")
)

// joinedEvent and endedEvent are the timeline entries of a member joining and
// recovering, as the incident writes them.
func joinedEvent(id inventory.EntityID, summary string) incident.Event {
	return incident.Event{At: at(2, 0), Entity: &id,
		Text: summary + " (" + describe(id) + ")"}
}

func endedEvent(id inventory.EntityID, summary string) incident.Event {
	e := joinedEvent(id, summary)
	e.Text = incident.RecoveredPrefix + e.Text
	return e
}

const (
	crashSummary   = "Container keeps crashing and is restarting with back-off"
	metricsSummary = "Autoscaler cannot read the metrics it scales on"
)

func toldIncident(reported int, events ...incident.Event) incident.Incident {
	return incident.Incident{Root: toldDep, State: incident.Open,
		Timeline: events, Reported: reported, ReportedKnown: true}
}

func TestToldFailuresAreWhatTheLastMessageCovered(t *testing.T) {
	probe := inventory.CoreID(kube.KindContainer, "shop", "service-a-2/app")
	p := toldIncident(4,
		joinedEvent(toldApp, crashSummary),
		joinedEvent(probe, "Container keeps failing its readiness probe: "+
			"3 failures, last: refused"),
		endedEvent(probe, "Container keeps failing its readiness probe"),
		joinedEvent(toldHPA, metricsSummary),
		endedEvent(toldHPA, metricsSummary))

	told := toldFailures(p)

	assert.True(t, told.crashing(toldApp))
	assert.True(t, told.toldAs(toldHPA, metricsSummary),
		"its recovery came after the last message")
	assert.NotContains(t, told, probe)
}

func TestARevisionExplainsOnlyWhatStillFails(t *testing.T) {
	metrics := detection.Finding{Entity: toldHPA, Summary: metricsSummary}
	crash := detection.Finding{Entity: toldApp, Summary: crashSummary}
	recovered := toldIncident(1, joinedEvent(toldApp, crashSummary),
		endedEvent(toldApp, crashSummary), joinedEvent(toldHPA, metricsSummary))
	assert.False(t, explainsTold(caseFacts{p: recovered,
		members: []detection.Finding{metrics}}),
		"the crash told recovered: the metrics explain nothing told")

	failing := toldIncident(1, joinedEvent(toldApp, crashSummary),
		joinedEvent(toldHPA, metricsSummary))
	assert.True(t, explainsTold(caseFacts{p: failing,
		members: []detection.Finding{crash, metrics}}))

	own := toldIncident(2, joinedEvent(toldHPA, metricsSummary))
	own.Root = toldHPA
	assert.False(t, explainsTold(caseFacts{p: own,
		members: []detection.Finding{metrics}}),
		"the root's own failure told again is no cause of it")

	own.Timeline = append(own.Timeline, endedEvent(toldHPA, metricsSummary))
	reworded := metrics
	reworded.Summary = "HPA shop/service-a targets Deployment service-a, " +
		"which does not exist."
	assert.True(t, explainsTold(caseFacts{p: own,
		members: []detection.Finding{reworded}}),
		"a finding that says why the told one failed explains it")
}

// A crash the last message covered does not make the incident "get
// worse" when the member is noted again, nor when it goes from exiting
// to backing off.
func TestWorseningLeavesOutACrashAlreadyTold(t *testing.T) {
	crash := crashFinding(detection.ModeCrashLoop)
	for name, told := range map[string]string{
		"same crash": crash.Summary,
		"exit":       "Init container exited with code 1",
	} {
		t.Run(name, func(t *testing.T) {
			p := badRollout()
			p.Members[crash.Key()] = crash
			p.Revision = 2
			p.Timeline = []incident.Event{joinedEvent(crash.Entity, told),
				joinedEvent(crash.Entity, crash.Summary)}
			p.Reported, p.ReportedKnown = 1, true
			d := incident.Decision{Action: incident.Update, Incident: p,
				Reason: incident.ReasonMaterialChange}
			note := Writer{}.Write(d, at(7, 0)).Note
			if strings.Contains(note, "is getting worse") {
				t.Fatalf("a told crash is no news: %s", note)
			}
		})
	}
}

func TestRootRoleLeadNeverSaysBecause(t *testing.T) {
	assert.Equal(t, "dns keeps crashing; it holds the resolver address",
		rootRoleLead("dns keeps crashing", "it holds the resolver address"))
	assert.Equal(t, "ctl keeps crashing, so the objects it reconciles "+
		"are not updated", rootRoleLead("ctl keeps crashing",
		"it is failing, so the objects it reconciles are not updated"))
}

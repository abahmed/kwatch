package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
)

func standingOngoing(name string) Ongoing {
	return Ongoing{Standing: true,
		Root: inventory.CoreID(kube.KindQuota, "batch", name)}
}

// A condition that fails nothing is "open", never "failing", in every
// line a digest has for an ongoing problem.
func TestOngoingLineOfAStandingConditionDoesNotSayFailing(t *testing.T) {
	o := standingOngoing("pod-cap")
	o.Since = extrasNow.Add(-time.Hour)

	assert.Contains(t, o.Line(extrasNow), "still open since")
	assert.NotContains(t, o.Line(extrasNow), "failing")
}

func TestUnchangedLineOfStandingConditionsSaysStillOpen(t *testing.T) {
	failing := Ongoing{Root: inventory.CoreID(kube.KindDeployment, "shop",
		"service-a")}

	assert.Equal(t, "Still open and unchanged: pod-cap",
		unchangedLine([]Ongoing{standingOngoing("pod-cap")}))
	assert.Equal(t, "Still open and unchanged (2): service-a, pod-cap",
		unchangedLine([]Ongoing{failing, standingOngoing("pod-cap")}),
		"a list with a condition in it is not all failures")
	assert.Equal(t, "Still failing and unchanged: service-a",
		unchangedLine([]Ongoing{failing}))
}

func TestMoreOngoingConditionsAreStillOpenNotFailing(t *testing.T) {
	var ongoing []Ongoing
	for range maxSummaryNamed + 2 {
		ongoing = append(ongoing, standingOngoing("pod-cap"))
	}

	msg := Writer{}.DigestWith(nil, nil, nil,
		DigestExtras{Ongoing: ongoing}, extrasNow)

	assert.Contains(t, msg.Plain(), "- +2 more still open")
	assert.Contains(t, msg.Note, "Two more still open")
	assert.NotContains(t, msg.Plain(), "more still failing")
	assert.NotContains(t, msg.Note, "more still failing")
	var bullets []string
	for _, b := range msg.Doc {
		if b.Kind == notification.Bullet {
			bullets = append(bullets, notification.Text(
				notification.Message{Doc: []notification.Block{b}}))
		}
	}
	assert.NotEmpty(t, bullets)
}

// A condition that degrades nothing, or a risk the incident only holds
// as advice, is standing; a failure is not.
func TestIsStandingTellsConditionsFromFailures(t *testing.T) {
	quota := inventory.CoreID(kube.KindQuota, "batch", "pod-cap")
	serviceA := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
	with := func(root inventory.EntityID, m ...detection.Finding,
	) incident.Incident {
		return incident.Incident{ID: "i", Root: root, Members: members(m...)}
	}
	cond := detection.Finding{Entity: quota, Reason: "ResourceQuotaExhausted",
		Health: detection.Degraded}
	fail := detection.Finding{Entity: serviceA, Reason: "CrashLoopBackOff",
		Health: detection.Failing}
	risk := detection.Finding{Entity: serviceA, Advisory: true,
		Reason: reasons.RiskSingleReplica}

	assert.True(t, IsStanding(with(quota, cond)))
	assert.True(t, IsStanding(with(serviceA, risk)))
	assert.False(t, IsStanding(with(serviceA, fail)))
	assert.False(t, IsStanding(with(serviceA, fail, risk)))
	assert.False(t, IsStanding(with(serviceA)), "nothing known: not a condition")
}

func TestReminderOfAnAdvisoryOnlyIncidentDoesNotSayFailing(t *testing.T) {
	serviceA := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
	p := advisoryIncident(serviceA, riskFinding(serviceA))
	p.Tier = incident.Digest

	title := Writer{}.OngoingTitle(p, nil,
		advisoryNow.Add(48*time.Hour))

	assert.NotContains(t, title, "still failing")
}

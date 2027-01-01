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
)

// loopedOOMSummary is the detector's summary of a container killed by
// its memory limit and waiting to be restarted.
const loopedOOMSummary = "Container is killed for exceeding its " +
	"memory limit and restarting"

// workloadOOM is the note of an incident on deployment api whose one
// failure is its container, killed at its 512Mi limit, with evidence.
func workloadOOM(t *testing.T, evidence ...detection.Evidence) string {
	t.Helper()
	root := inventory.CoreID(kube.KindDeployment, "shop", "api")
	id := inventory.CoreID(kube.KindContainer, "shop", "api-1/app")
	p := incident.Incident{
		ID: "oom-once", Root: root, Tier: incident.Notify,
		State: incident.Open, Opened: writerNow.Add(-time.Minute),
		Members: members(detection.Finding{Entity: id,
			Reason: reasons.OOMKilled, Severity: detection.Critical,
			Since: writerNow.Add(-time.Minute), Summary: loopedOOMSummary,
			Place: &detection.Place{Container: "app",
				Path: "resources.limits.memory", Value: "512Mi"},
			Evidence: append([]detection.Evidence{
				{Label: detection.EvidenceMemoryLimit, Value: "512Mi"},
			}, evidence...)}),
	}
	return Writer{}.Write(announce(p), writerNow).Note
}

func TestLoneMemoryKillAfterALongRunIsSaidOnce(t *testing.T) {
	got := workloadOOM(t, ev("restarts", "1"),
		ev(detection.EvidenceRanFor, "10h57m"),
		ev(detection.EvidenceMemoryHistory, "none before the kill"))

	assert.Contains(t, got, "api in shop ran out of memory once, after "+
		"running for 11 hours.")
	assert.NotContains(t, got, "keeps running out of memory")
	assert.NotContains(t, got, "Its last run lasted",
		"the lead says the run already")
	assert.NotContains(t, got, "raise the memory limit",
		"one kill with no reading near the limit shows no need above it")
}

func TestLoneMemoryKillAtTheLimitKeepsTheFix(t *testing.T) {
	got := workloadOOM(t, ev("restarts", "1"),
		ev(detection.EvidenceRanFor, "1h59m"),
		ev(detection.EvidenceMemoryPeak, "505Mi"))

	assert.Contains(t, got, "ran out of memory once, after running for "+
		"two hours.")
	assert.Contains(t, got, "Fix: raise the memory limit of container "+
		"app in deployment/api above 512Mi.")
}

func TestRepeatedMemoryKillsKeepTheirWords(t *testing.T) {
	got := workloadOOM(t, ev("restarts", "4"),
		ev(detection.EvidenceRanFor, "3h59m"),
		ev(detection.EvidenceRestartSpan, "1h1m"),
		ev(detection.EvidenceMemoryHistory, "none before the kill"))

	assert.Contains(t, got, "api in shop keeps running out of memory.")
	assert.Contains(t, got, "Its last run lasted four hours")
	assert.Contains(t, got, "Fix: raise the memory limit of container "+
		"app in deployment/api above 512Mi.")
}

func TestTwoKillsBelowTheLimitGiveNoPlainFix(t *testing.T) {
	got := workloadOOM(t, ev("restarts", "2"),
		ev(detection.EvidenceKilledAfter, "110 seconds"),
		ev(detection.EvidenceMemoryPeak, "401Mi"),
		ev(detection.EvidenceRestartSpan, "12h2m"))

	assert.Contains(t, got, "api in shop keeps running out of memory.")
	assert.NotContains(t, got, "Fix: raise the memory limit",
		"no reading reached the limit and the kills are not yet "+
			"repeated enough to show the limit binds")
}

func TestQuickKillOnceIsNotALoneKill(t *testing.T) {
	got := workloadOOM(t, ev("restarts", "1"),
		ev(detection.EvidenceKilledAfter, "10 seconds"),
		ev(detection.EvidenceMemoryHistory, "none before the kill"))

	assert.Contains(t, got, "keeps running out of memory",
		"a kill right after starting is a crash loop's, not a long run's")
}

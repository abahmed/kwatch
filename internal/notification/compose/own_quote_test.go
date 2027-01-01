package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// stuckPod is a pod with one finding and no cause.
func stuckPod(f detection.Finding) incident.Incident {
	id := inventory.CoreID(kube.KindPod, "x", "api-1")
	f.Entity, f.Severity, f.Since = id, detection.Warning, writerNow
	return incident.Incident{ID: "quote-1", Root: id,
		Tier: incident.Notify, State: incident.Open, Opened: writerNow,
		Members: members(f)}
}

func TestListLineQuotesTheMembersOwnError(t *testing.T) {
	p := failingAPI(reasons.CrashLoopBackOff,
		said("error", "panic: connection refused"))

	got := withOwnQuote("api in x keeps crashing.", announce(p), writerNow)

	assert.Contains(t, plainQuotes(got), `"panic: connection refused"`)
}

func TestNoteQuotesAWarningEventWhenNothingElseSaysWhy(t *testing.T) {
	p := stuckPod(detection.Finding{Reason: reasons.VolumeAttachmentFailure,
		Summary: "A volume cannot be mounted",
		Evidence: []detection.Evidence{said("event",
			"MountVolume.SetUp failed: password=hunter2secret rejected")}})

	msg := Writer{}.Write(announce(p), writerNow)

	assert.Contains(t, msg.Note, `Kubernetes says "`)
	assert.Contains(t, msg.Note, "rejected")
	assert.NotContains(t, msg.Note, "hunter2secret")
	assert.NotContains(t, msg.Short, "hunter2secret")
}

func TestNoteSkipsAnEventThatSaysNothing(t *testing.T) {
	p := stuckPod(detection.Finding{Reason: reasons.VolumeAttachmentFailure,
		Summary: "A volume cannot be mounted",
		Evidence: []detection.Evidence{said("event",
			"timed out waiting for the condition")}})

	msg := Writer{}.Write(announce(p), writerNow)

	assert.NotContains(t, msg.Note, "Kubernetes says")
}

func TestBarePodQuotesItsContainersError(t *testing.T) {
	p := stuckPod(detection.Finding{Reason: reasons.Unschedulable,
		Summary: "Pod failed"})
	container := detection.Finding{
		Entity: inventory.CoreID(kube.KindContainer, "x", "api-1/app"),
		Reason: reasons.ExitAborted, Severity: detection.Warning,
		Since: writerNow, Summary: "Container exited",
		Evidence: []detection.Evidence{said("error", "duplicate key")}}
	for key, f := range members(container) {
		p.Members[key] = f
	}

	got := podError(gatherFacts(announce(p), writerNow, nil))

	assert.Equal(t, "duplicate key", got)
}

func TestNoteSaysWhatTheReadinessCheckGot(t *testing.T) {
	p := failingAPI(reasons.WorkloadNeverReady, said("readiness probe",
		"Readiness probe failed: HTTP probe failed with statuscode: 503"))
	f := gatherFacts(announce(p), writerNow, nil)

	got := probeAnswerSentences(f, nil)

	if assert.Len(t, got, 1) {
		assert.Equal(t, "Its readiness check answers HTTP 503.", got[0].text)
	}
}

func TestNoteQuotesTheEventOfAFaultyClaimThatIsTheCause(t *testing.T) {
	id := inventory.CoreID(kube.KindPVC, "shop", "pgdata")
	p := incident.Incident{ID: "claim-1", Root: id, Tier: incident.Notify,
		State: incident.Open, Opened: writerNow,
		Cause: &rootcause.CauseRecord{Root: id, Score: 0.9,
			Rule: "volume-reported-faulty"},
		Members: members(detection.Finding{Entity: id,
			Reason:   reasons.PersistentVolumeClaim,
			Severity: detection.Warning, Since: writerNow,
			Summary: "Kubernetes reported VolumeConditionAbnormal",
			Evidence: []detection.Evidence{said("event",
				"Volume pv-pgdata is not accessible")}})}

	msg := Writer{}.Write(announce(p), writerNow)

	assert.Contains(t, msg.Note,
		`Kubernetes says "Volume pv-pgdata is not accessible".`)
}

// A workload whose own pod cannot pull a missing tag quotes the pull
// error the back-off note ends with, which ownError drops as noise.
func TestWorkloadQuotesItsPodsMissingTag(t *testing.T) {
	const ref = "registry.example.com/api:1.8.2"
	note := "Back-off pulling image \"" + ref + "\": ErrImagePull: " +
		"failed to resolve reference \"" + ref + "\": " + ref +
		": not found"
	p := failingAPI(reasons.ImagePullBackOff, said("message", note))
	p.Members = members(detection.Finding{Entity: p.Root,
		Reason:   reasons.ProgressDeadlineExceeded,
		Severity: detection.Critical, Since: writerNow,
		Summary: "Rollout stalled"}, onlyMember(p))
	p.Cause = &rootcause.CauseRecord{Root: p.Root, Score: 0.9,
		Rule: explain.RuleCalledServiceBackendsFailing}

	got := podError(gatherFacts(announce(p), writerNow, nil))

	assert.Equal(t, note, got)
}

func onlyMember(p incident.Incident) detection.Finding {
	for _, f := range p.Members {
		return f
	}
	return detection.Finding{}
}

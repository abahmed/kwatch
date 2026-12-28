package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
)

func attemptFacts() caseFacts {
	api := inventory.CoreID(kube.KindDeployment, "shop", "service-b")
	change := inventory.Change{Entity: api, Actor: "alice", Revision: "15",
		At: at(30, 0)}
	return caseFacts{now: at(40, 0), fix: &change, p: incident.Incident{
		Root: api, Attempt: &change, Resolved: at(48, 0)}}
}

func TestAttemptSentencesSayWhatStartedAndWhatFailed(t *testing.T) {
	f := attemptFacts()
	if got := attemptSentences(f)[0].text; got !=
		"Rollout 15 of service-b in shop started at 14:30 UTC (alice); "+
			"watching." {
		t.Errorf("started: %q", got)
	}
	if got := stillFailingSentences(f)[0].text; got !=
		"service-b in shop is still failing 10 minutes after "+
			"rollout 15 (alice)." {
		t.Errorf("late: %q", got)
	}
	want := "Recovered 18 minutes after rollout 15 (alice)"
	if got := recoveredAfterPhrase(f); got != want {
		t.Errorf("resolve: %q, want %q", got, want)
	}
	f.p.Attempt = nil
	if recoveredAfterPhrase(f) != "" {
		t.Error("without an attempt the usual wording stays")
	}
}

// The resolve measures a fix against the moment the failures cleared, not
// against the end of the resolve hold that followed.
func TestRecoveredAfterMeasuresToTheRecovery(t *testing.T) {
	f := attemptFacts()
	f.p.RecoveringSince = at(40, 0)
	f.p.Opened = at(0, 0)
	f.p.Resolved = at(48, 0)
	want := "Recovered 10 minutes after rollout 15 (alice)"
	if got := recoveredAfterPhrase(f); got != want {
		t.Errorf("recovered = %q, want %q", got, want)
	}
}

// A recovery long after the attempt is told as a person would say it.
func TestRecoveredAfterWritesLongSpansInWords(t *testing.T) {
	f := attemptFacts()
	f.p.Resolved = f.fix.At.Add(72 * time.Hour)
	want := "Recovered three days after rollout 15 (alice)"
	if got := recoveredAfterPhrase(f); got != want {
		t.Errorf("recovered = %q, want %q", got, want)
	}
}

// A new failure without an error text is told by what fails now.
func TestNewFailureWithoutAnErrorSaysWhatFails(t *testing.T) {
	f := attemptFacts()
	f.reason = incident.ReasonFixStillFailing
	f.p.Pending.MarkNewFailure(&detection.Finding{
		Entity: inventory.CoreID(kube.KindContainer, "shop",
			"service-b-1/app"),
		Mode: detection.ModeCrashLoop, Summary: "Container keeps crashing"})
	got := stillFailingSentences(aboutNewFailure(f))
	if want := "service-b in shop is still failing 10 minutes after " +
		"rollout 15 (alice), with a different failure."; got[0].text != want {
		t.Errorf("lead = %q, want %q", got[0].text, want)
	}
	if want := "Now it keeps crashing."; got[1].text != want {
		t.Errorf("proof = %q, want %q", got[1].text, want)
	}
}

// A message may be read by a provider that shows only the Short: it must
// say what the update is about.
func TestAttemptShortNamesTheWorkload(t *testing.T) {
	f := attemptFacts()
	cm := inventory.CoreID(kube.KindConfigMap, "shop", "app-config")
	other := inventory.Change{Entity: cm, At: at(30, 0)}
	f.p.Attempt = &other
	for name, sentences := range map[string][]sentence{
		"started": attemptSentences(f), "still failing": stillFailingSentences(f),
	} {
		var msg notification.Message
		fill(&msg, "🟠", sentences)
		if !strings.Contains(msg.Short, "service-b") {
			t.Errorf("%s: Short %q does not name the workload", name,
				msg.Short)
		}
	}
}

func TestClockNamesItsZone(t *testing.T) {
	if got := clock(at(30, 0)); got != "14:30 UTC" {
		t.Errorf("clock = %q", got)
	}
}

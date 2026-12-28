package compose

import (
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// attemptSentences say that someone changed the incident's workload, or
// the configuration it uses, while it was open: "Rollout 15 of service-b
// started at 21:30 UTC (alice); watching." A change to something other
// than the failing workload names the workload it is watching, so the
// Short of the update still says what it is about.
func attemptSentences(f caseFacts) []sentence {
	change := f.p.Attempt
	if change == nil {
		return nil
	}
	return []sentence{{part: partLead, text: attemptStarted(f, *change) +
		" at " + clock(change.At) + byWho(change.Actor) + "; watching" +
		watchedWorkload(f, *change) + "."}}
}

// watchedWorkload is " service-b in shop" when the change is to something
// else than the incident's own subject, and nothing when the sentence
// already names the subject.
func watchedWorkload(f caseFacts, change inventory.Change) string {
	subject := leadSubject(f)
	if zeroID(subject) || subject == change.Entity {
		return ""
	}
	return " " + placedName(subject)
}

// attemptWords name the change with who made it: "rollout 15 (alice)",
// or, when it put back an earlier version, "the rollback (rollout 15,
// alice)".
func attemptWords(
	f caseFacts, change inventory.Change, actor string,
) string {
	if !f.p.RolledBack(change) {
		return attemptName(change) + byWho(actor)
	}
	var parts []string
	if change.Revision != "" {
		parts = append(parts, "rollout "+change.Revision)
	}
	if who := person(actor); who != "" {
		parts = append(parts, who)
	}
	if len(parts) == 0 {
		return "the rollback"
	}
	return "the rollback (" + strings.Join(parts, ", ") + ")"
}

// attemptFailedSentences say, in a reminder, that the latest fix attempt
// did not end the incident: "It did not recover after rollout 15 (alice) on
// 2 Jan."
func attemptFailedSentences(f caseFacts) []sentence {
	change := f.p.Attempt
	if change == nil || !f.p.AttemptFailed() {
		return nil
	}
	return []sentence{{part: partHistory, text: "It did not recover after " +
		attemptWords(f, *change, change.Actor) + " on " +
		change.At.UTC().Format("2 Jan") + "."}}
}

// attemptStarted is the news of a change: "Rollout 15 of service-b
// started" or "Config map app-config changed".
func attemptStarted(f caseFacts, change inventory.Change) string {
	name := f.leadName(change.Entity)
	if incident.IsWorkload(change.Entity.Kind) {
		if change.Revision != "" {
			return "Rollout " + change.Revision + " of " + name + " started"
		}
		return "A rollout of " + name + " started"
	}
	return upperFirst(f.leadName(change.Entity)) + " changed"
}

// attemptName is how a later sentence refers to the change: "rollout 15",
// "the rollout of service-b" or "the change to config map app-config".
func attemptName(change inventory.Change) string {
	if incident.IsWorkload(change.Entity.Kind) {
		if change.Revision != "" {
			return "rollout " + change.Revision
		}
		return "the rollout of " + change.Entity.Name
	}
	return "the change to " + shortName(change.Entity)
}

// byWho is " (alice)", or nothing for a change nobody signed or that
// Kubernetes' own controllers made.
func byWho(actor string) string {
	if who := person(actor); who != "" {
		return " (" + who + ")"
	}
	return ""
}

// recoveredAfterPhrase is how a resolve names the change that came before
// the recovery, when the incident recorded it as an attempt: "Recovered
// 18 minutes after rollout 15 (alice)". It states the order of the two,
// not that one caused the other.
func recoveredAfterPhrase(f caseFacts) string {
	if f.fix == nil || f.p.Attempt == nil {
		return ""
	}
	text := "Recovered "
	after := f.p.RecoveredAt().Sub(f.fix.At)
	if after >= time.Minute {
		span := minutesWords(after)
		if after >= time.Hour {
			span = humanDuration(after)
		}
		text += span + " "
	}
	return text + "after " + attemptWords(f, *f.fix, f.fix.Actor)
}

// minutesWords writes a span in digits, as the thread's times are
// written: "10 minutes", "1 minute".
func minutesWords(d time.Duration) string {
	n := int(d.Round(time.Minute) / time.Minute)
	if n < 1 {
		return "under a minute"
	}
	if n == 1 {
		return "1 minute"
	}
	return strconv.Itoa(n) + " minutes"
}

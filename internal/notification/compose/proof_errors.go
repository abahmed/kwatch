package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// errorSentences quote the failure's own error, else the first error
// line investigation found, else the last line the application wrote.
func errorSentences(f caseFacts) []sentence {
	if !f.ok || hasProof(nodeWhySentences(f)) {
		return nil
	}
	said := errorSaid(f)
	switch {
	case ownLogCause(f.p.Cause) && onlyWaits(said):
		// The kubelet only repeats that it waits; the cause was read
		// from what it said before.
		return ownLogSentences(f, "")
	case rootcause.MissingImage(said) != "" && !blamesAnother(f):
		return []sentence{{part: partProof, weight: weightError,
			text: missingImageText(said)}}
	case pullNoise.MatchString(said):
		if answer := pullAnswer(f, said); answer != nil {
			return answer
		}
	case said != "" && quotedElsewhere(f, said):
		return nil
	case said != "" && !restartNoise.MatchString(said):
		out := likelyCause(f, said)
		if ownLogCause(f.p.Cause) {
			// The sentence quotes the line itself.
			return out
		}
		return append(out, sentence{part: partProof, weight: weightError,
			text: errorIntro(f) + " " + namedError(f, said, out) +
				quoted(said) + "."})
	}
	if kept := keptLogCause(f); kept != nil {
		return kept
	}
	if first := investigatedError(f); first != nil {
		return first
	}
	if last := lastLine(f.output); last != "" {
		return []sentence{{part: partProof, weight: weightError,
			text: "Its last output was " + quoted(last) + "."}}
	}
	return nil
}

// pullAnswer says that the image cannot be pulled, or what the registry
// answered when the lead says that already.
func pullAnswer(f caseFacts, said string) []sentence {
	if !strings.Contains(leadText(f), " pull") {
		return []sentence{{part: partProof, weight: weightError,
			text: pullSentence(f)}}
	}
	return unsaidAnswer(f, said)
}

// onlyWaits reports a kubelet note that says it waits before the next
// try, and nothing about why.
func onlyWaits(said string) bool {
	return pullNoise.MatchString(said) || restartNoise.MatchString(said)
}

// errorSaid is the failure's own error line, empty when it is the
// kubelet failing to read the log: that is not the app's error.
func errorSaid(f caseFacts) string {
	said := evidence(f.lead, "error", "message")
	if said == "" {
		said = podError(f)
	}
	if kube.IsRuntimeLogFailure(said) {
		return ""
	}
	return said
}

// quotedElsewhere reports an error line another sentence of the
// message already quotes.
func quotedElsewhere(f caseFacts, said string) bool {
	return quotedByMissingService(f, said) || quotedByStartLead(f, said) ||
		quotedByCustomDetail(f, said) || quotedByProbeLead(f, said) ||
		quotedBySelfLead(f, said)
}

// namedError says what kind of error the text is ("a rejected
// password: ") when the message has no cause to say it. With a cause
// the cause sentence already tells what the error means.
func namedError(f caseFacts, said string, likely []sentence) string {
	if f.p.Cause != nil || f.possible != nil || len(likely) > 0 {
		return ""
	}
	if kind, ok := explain.ErrorKind(said); ok {
		return kind + ": "
	}
	return ""
}

// usageSentences state how full something is: "It is at 94% of 20 GiB."
// or "etl uses about 11 GiB."
func usageSentences(f caseFacts) []sentence {
	var out []sentence
	for _, s := range f.members {
		used := evidence(s, "used")
		if used == "" {
			continue
		}
		subject := "It"
		if s.Entity != f.lead.Entity {
			subject = nameFrom(f.p.Root, s.Entity)
		}
		text := subject + " uses " + humanBytes(used)
		if strings.HasSuffix(used, "%") {
			text = subject + " is at " + usedOfWords(used, s)
		}
		out = append(out, sentence{part: partProof, weight: weightUsage,
			text: endSentence(text + volumeUsersTail(s))})
	}
	return out
}

// schedulerSentences say why the scheduler rejects every node: the
// investigated node counts, else the scheduler's own words.
func schedulerSentences(f caseFacts) []sentence {
	out := schedulerNumbers(f)
	if len(oversizedSentence(f)) > 0 {
		// The cause already says both numbers.
		out = nil
	}
	if counted := investigatedScheduler(f); counted != nil {
		return append(out, counted...)
	}
	for _, s := range f.members {
		if said := evidence(s, "scheduler"); said != "" {
			return append(out, sentence{part: partProof,
				weight: weightScheduler,
				text:   "The scheduler says " + quoted(said) + "."})
		}
	}
	return out
}

// reasonConsequences say what the lead's own condition breaks. An
// expired certificate in use is stated as used: whether a client
// rejects it is not seen.
var reasonConsequences = map[string]string{
	reasons.TLSCertExpired:         "It is still in use.",
	reasons.WebhookNoEndpoints:     webhookRejected,
	reasons.WebhookBackendNotFound: webhookRejected,
}

// webhookRejected says what a webhook with a dead backend did: it
// fails closed, and the API server rejected requests because of it.
const webhookRejected = "It fails closed (failurePolicy Fail) and the " +
	"API server has rejected requests because of it."

// idleWebhookText says what a fail-closed webhook nothing was refused
// by yet does. When its rules cover objects that exist now, their
// creates and updates are refused: the lead says so when it is the
// webhook's own summary, else this sentence does.
func idleWebhookText(f caseFacts) string {
	names := evidence(f.lead, detection.EvidenceWebhookIntercepts)
	switch {
	case names != "" && f.p.Root == f.lead.Entity:
		return ""
	case names != "":
		return "It fails closed (failurePolicy Fail) and covers " +
			names + " that exist now: their creates and updates are " +
			"rejected right now."
	}
	return "It fails closed (failurePolicy Fail); no request has been " +
		"rejected so far."
}

// consequenceSentences say what the lead's condition breaks. A webhook
// blocks requests only when its failurePolicy is Fail: critical once a
// request was refused, a warning before, and then it says so.
// An expired certificate is said to be in use only when something uses
// it, which is also what makes it critical, and nothing that uses it
// fails yet; one nothing references is stated as a fact and breaks
// nothing.
func consequenceSentences(f caseFacts) []sentence {
	text, ok := reasonConsequences[f.lead.Reason]
	if !f.ok || !ok {
		return nil
	}
	webhook := f.lead.Reason == reasons.WebhookNoEndpoints ||
		f.lead.Reason == reasons.WebhookBackendNotFound
	expired := f.lead.Reason == reasons.TLSCertExpired
	if s, ok := conversionConsequence(f, webhook); ok {
		return s
	}
	if webhook && f.lead.Severity == detection.Warning {
		text := idleWebhookText(f)
		if text == "" {
			return nil
		}
		return []sentence{{part: partConsequence, weight: 1, text: text}}
	}
	if (webhook || expired) && f.lead.Severity != detection.Critical ||
		expired && usersFail(f) {
		return nil
	}
	return []sentence{{part: partConsequence, weight: 1, text: text}}
}

// usersFail reports a member on another entity than the lead's: what
// uses the certificate fails, which says more than that it is in use.
func usersFail(f caseFacts) bool {
	for _, m := range f.members {
		if m.Entity != f.lead.Entity && !m.Advisory {
			return true
		}
	}
	return false
}

// likelyCause words what the log reader names from the error line when
// no marker does and the incident has no cause of its own: "Likely
// cause: credentials the server rejects." A cause the markers give is
// told as "Cause" by the sentences that state it.
func likelyCause(f caseFacts, said string) []sentence {
	if ownLogCause(f.p.Cause) {
		return ownLogSentences(f, said)
	}
	if f.noLogLines || f.p.Cause != nil || f.possible != nil {
		return nil
	}
	name, ok := explain.LikelyCause(said)
	if !ok {
		return nil
	}
	return []sentence{{part: partCause, weight: 100,
		reason: reasonCategory, text: LikelyCausePrefix + name + "."}}
}

// LikelyCausePrefix starts the sentence of a cause read from a log
// line; the dashboard keys its hint on it.
const LikelyCausePrefix = "Likely cause: "

// readCause reports a likely cause read from the error line, which the
// sentences that say no cause is known then stay silent for.
func readCause(f caseFacts) bool {
	if !f.ok || hasProof(nodeWhySentences(f)) {
		return false
	}
	said := errorSaid(f)
	if said == "" || pullNoise.MatchString(said) ||
		quotedElsewhere(f, said) || restartNoise.MatchString(said) {
		return false
	}
	return len(likelyCause(f, said)) > 0
}

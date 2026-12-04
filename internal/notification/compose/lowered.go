package compose

import (
	"strconv"

	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/incident"
)

// loweredSentences say, to the paging providers alone, that an incident
// that paged is no longer urgent: the previous version serves again and
// only the new rollout fails (incident.ReasonTierLowered). Like every
// message it names the cluster, through the subject.
func loweredSentences(f caseFacts) []sentence {
	subject := leadSubject(f)
	if f.p.EasedUnchanged() {
		return unchangedSentences(capitalName(subject,
			f.leadName(subject)))
	}
	return []sentence{{part: partLead, text: endSentence(capitalName(
		subject, f.leadName(subject)+" is no longer urgent: the previous "+
			"version serves again; only the new rollout fails"))}}
}

// unchangedSentences say, to the thread and the pagers, that the page
// of name, which has failed the same way for incident.PageUnchangedFor,
// is no longer urgent (incident.Incident.EasedUnchanged).
func unchangedSentences(name string) []sentence {
	days := strconv.Itoa(int(incident.PageUnchangedFor / format.Day))
	return []sentence{{part: partLead, text: name + " has been failing " +
		"unchanged for " + days + " days: moved from urgent to needs " +
		"attention. A new or worse failure pages again."}}
}

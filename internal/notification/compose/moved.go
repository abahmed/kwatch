package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// movedNote is the close of an incident whose failures another incident
// took over, in the words of the thread that reads it: no incident ids,
// no claim that anything is healthy. When the chat never shows that
// incident, it says where to find it instead (movedWhere).
func movedNote(f caseFacts) []sentence {
	out := []sentence{{part: partLead, text: movedLead(f)}}
	if where := movedWhere(f.p.Moved.IntoReach); where != "" {
		out = append(out, sentence{part: partFollowUp, text: where})
	}
	return out
}

// movedLead is the "Moved: …" sentence that names where the failures
// went.
func movedLead(f caseFacts) string {
	p := f.p
	if p.SupersededRoot == (inventory.EntityID{}) {
		return "Moved: the failures of " + f.leadName(p.Root) +
			" are now part of another incident and are not resolved."
	}
	if p.SupersededRoot.Kind == explain.KindFailureSignature {
		// The signature's name is normalised error words, not an
		// object: say what the other incident is about instead.
		return "Moved: this is now part of the incident of workloads " +
			"failing with the same error" + f.clusterTag() + "."
	}
	return "Moved: this is now part of " + theShortName(p.SupersededRoot) +
		movedNoun(p.Mode) + movedPlace(p.SupersededRoot) +
		f.clusterTag() + "."
}

// movedWhere says where the incident the failures moved into can be
// found when no chat message will ever show it, so the thread does not
// point at nothing; "" when the chat has it.
func movedWhere(reach incident.MovedReach) string {
	switch reach {
	case incident.ReachSummary:
		return "That incident is Low, so kwatch posts nothing about it " +
			"here: find it in the daily summary."
	case incident.ReachNone:
		return "That incident needs no alert, so kwatch posts nothing " +
			"about it here or in the daily summary."
	}
	return ""
}

// movedNoun words what failed: a crash, or else a failure.
func movedNoun(mode detection.Mode) string {
	if mode == detection.ModeCrashLoop {
		return " crash"
	}
	return " failure"
}

// movedPlace is " in staging" for an object of a namespace.
func movedPlace(id inventory.EntityID) string {
	if id.Namespace == "" {
		return ""
	}
	return " in " + id.Namespace
}

// left reports a "failing again" update of a failure that never
// stopped: it left the incident it was moved into while still failing.
func left(f caseFacts) bool {
	return !zeroID(f.p.Pending.LeftFrom())
}

// leftSentences say that such a failure is back in its own thread:
// "service-a in shop is still failing and is no longer part of the np1
// incident." It never stopped, so it counts no return.
func leftSentences(f caseFacts) []sentence {
	subject := leadSubject(f)
	text := f.leadName(subject) +
		" is still failing and is no longer part of " + leftPart(f)
	out := append([]sentence{{part: partLead,
		text: capitalName(subject, endSentence(text))}},
		causedBySentences(f)...)
	return append(out, strongestProof(f)...)
}

// leftPart names the incident the failure left, as movedLead does.
func leftPart(f caseFacts) string {
	from := f.p.Pending.LeftFrom()
	if from.Kind == explain.KindFailureSignature {
		return "the incident of workloads failing with the same error" +
			f.clusterTag()
	}
	return theShortName(from) + " incident" + movedPlace(from) +
		f.clusterTag()
}

// theShortName is the short name after "the", which some short names,
// such as "the Kubernetes API", already begin with.
func theShortName(id inventory.EntityID) string {
	return "the " + strings.TrimPrefix(shortName(id), "the ")
}

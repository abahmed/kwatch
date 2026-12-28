package compose

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
)

// The update after a fix attempt that failed in a new way is about that
// new failure: what it says, what likely causes it and what to look at
// next. What the thread was told of the failure before it stays there.

// aboutNewFailure narrows the facts of such an update to the failure that
// began after the attempt. The cause found for the earlier failure does
// not explain this one, nor does undoing the release it blamed, so
// neither is repeated: only a cause read from the new error itself stays.
func aboutNewFailure(f caseFacts) caseFacts {
	fails := f.p.Pending.NewFailure()
	if f.reason != incident.ReasonFixStillFailing || fails == nil {
		return f
	}
	f.lead, f.ok = *fails, true
	f.members = []detection.Finding{*fails}
	f.p.Members = map[detection.Key]detection.Finding{
		fails.Key(): *fails}
	f.possible, f.confirmed = nil, ""
	said := evidence(*fails, detection.EvidenceError)
	if !ownLogCause(f.p.Cause) || f.p.Cause.SharedError != said {
		f.p.Cause = nil
	}
	return f
}

// stillFailingSentences say, once, that the incident fails in a new way
// since the fix attempt: "service-b in shop is still failing 10 minutes
// after the rollback (rollout 15, alice), with a new error." Then the
// error, its likely cause and the next step for it. The subject comes
// first, so the Short names it.
func stillFailingSentences(f caseFacts) []sentence {
	change := f.p.Attempt
	if change == nil {
		return nil
	}
	subject := leadSubject(f)
	if zeroID(subject) {
		subject = change.Entity
	}
	lead := f.leadName(subject) + " is still failing " +
		minutesWords(f.now.Sub(change.At)) + " after " +
		attemptWords(f, *change, change.Actor)
	fails := f.p.Pending.NewFailure()
	if fails == nil {
		return []sentence{{part: partLead,
			text: capitalName(subject, lead+".")}}
	}
	how, proof := ", with a new error.", errorSentences(f)
	if evidence(*fails, detection.EvidenceError) == "" {
		how = ", with a different failure."
		proof = append([]sentence{{part: partProof,
			text: endSentence("Now it " +
				predicate(fails.Entity, fails.Summary))}}, proof...)
	}
	out := append([]sentence{{part: partLead,
		text: capitalName(subject, lead+how)}}, proof...)
	return append(out, actionSentences(f)...)
}

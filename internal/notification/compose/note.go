package compose

import (
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// caseFacts is everything a sentence writer may read about one decision.
type caseFacts struct {
	p       incident.Incident
	members []detection.Finding
	// lead is the finding the lead sentence is about: the root's own
	// condition, or the most severe member. ok is false without members.
	lead   detection.Finding
	ok     bool
	now    time.Time
	fix    *inventory.Change
	reason incident.Reason
	// output is the application's own recent output, already redacted.
	output []string
	// evidence holds the facts investigation found, already redacted.
	evidence []incident.Fact
	// cluster is the configured cluster name, said once in the lead.
	cluster string
	// changes are the latest changes next to an incident with no cause,
	// newest first, set by the pipeline.
	changes []inventory.Change
	// window is the stretch between the root's last healthy mark and the
	// first failure, with the changes inside it, set by the pipeline.
	window *incident.HealthWindow
	// wake is the cluster wake-up the problem began in, set by the
	// pipeline.
	wake *incident.WakeContext
	// causeState is what the pipeline found when it looked at the stated
	// cause again as the incident resolved.
	causeState incident.CauseState
	// reach is where users reach what is affected, set by the pipeline.
	reach []incident.Reach
	// replicas is how many replicas the root workload has ready, when
	// known, set by the pipeline.
	replicas   *incident.ReplicaCount
	release    *incident.ReleaseNumbers
	claimQuota *incident.ClaimQuota
	// gathered are the checks whose read came back ok, and confirmed
	// says why gathered evidence proves the cause (investigate confirms
	// only an incident with a cause or a failing root); both empty in
	// Community.
	gathered  map[string]bool
	confirmed string
	worked    map[inventory.EntityID]bool // incident.WorkedBefore
	// rootUnseen is set when the check that reads the root itself came
	// back absent: a proof then cannot confirm the cause.
	rootUnseen bool
	// asAnnounced names the subject people were told about in a resolve
	// (see incident.Decision.AsAnnounced).
	asAnnounced bool
	// subjectFailing: the subject still fails under a root of its own
	// (incident.Decision.SubjectFailing).
	subjectFailing bool
	// keepsComing marks the one update that says the incident keeps
	// coming back (incident.Decision.KeepsComingBack).
	keepsComing bool
	// recurring marks an update of an incident that keeps coming back:
	// a later return is one short sentence, or a digest line.
	recurring bool
	// heldBack is what held the incident back after people were told
	// about it, said in the lead of its resolve.
	heldBack *incident.HeldBack
	// community writes the Community message: the lead stops before the
	// cause and causeTeaser tells only its category.
	community bool
	// noLogLines drops the likely cause read from the error line
	// (rootcause.logLines: false).
	noLogLines bool
	// inList: the lead is one line of a list, which stays short.
	inList bool
	// changeSeen is set when the decision before its Community copy
	// had a recent change to name: the copy no longer carries it.
	changeSeen bool
	// possible is a cause kwatch could not confirm, taken out of p and
	// told only as a possibility, and symptom the subject its lead
	// speaks of instead (cause_unconfirmed.go).
	possible *rootcause.CauseRecord
	symptom  inventory.EntityID
}

func gatherFacts(d incident.Decision, now time.Time, fix *inventory.Change,
) caseFacts {
	f := caseFacts{p: withoutCircularCause(d.Incident),
		members: sortedMembers(d.Incident), now: now, fix: fix,
		reason: d.Reason, output: d.Facts.Output,
		evidence: d.Facts.Evidence, changes: d.Facts.Changes,
		window: d.Facts.Window, wake: d.Facts.Wake,
		causeState: d.Facts.Cause, reach: d.Facts.Reach,
		replicas: d.Facts.Replicas, release: d.Facts.Release,
		claimQuota: d.Facts.ClaimQuota, worked: d.Facts.Worked,
		gathered: incident.GatheredChecks(d.Facts.Report)}
	if c := d.Facts.Correlation; c != nil {
		f.confirmed = c.Confirmed
	}
	f.rootUnseen = rootUnseen(f.p, d.Facts.Report)
	f.asAnnounced = d.AsAnnounced
	f.subjectFailing = d.SubjectFailing
	f.keepsComing, f.recurring = d.KeepsComingBack, d.Recurring
	f.heldBack = d.Facts.HeldBack
	if own := rootFinding(f.p, f.members); own != nil {
		f.lead, f.ok = *own, true
	} else if failures := failing(f.members); len(failures) > 0 {
		f.lead, f.ok = leadFailure(f.p.Root, causeFirst(f.p, failures)),
			true
	}
	f.unconfirm()
	return f
}

// failing keeps the members that are failures. Configuration risks
// (advisory findings) are never the state of a message: they only feed
// riskSentences.
func failing(members []detection.Finding) []detection.Finding {
	var out []detection.Finding
	for _, m := range members {
		if !m.Advisory {
			out = append(out, m)
		}
	}
	return out
}

// part is where a sentence goes in a note. Parts are read in this
// order; within one part the heavier sentence comes first.
type part uint8

const (
	partLead part = iota
	partCause
	partProof
	partChanges
	partConsequence
	partUnverified
	partRecurrence
	// partHistory is the 30-day count and last fix, kept in Community.
	partHistory
	// partFollowUp says what kwatch does next: reminders held by an
	// ack, the next message of a flapping incident.
	partFollowUp
	// partPlace is the line that names the setting to change.
	partPlace
	// partGrouped counts the other findings grouped in the incident.
	partGrouped
	partAction
	// partChecked is last so a cut message loses it first.
	partChecked
	// partHint is the Community note that names what Pro adds.
	partHint
)

// maxProof bounds the proof: one or two facts convince, more is noise.
const maxProof = 2

// factKey names a fact a note must say only once, whichever sentence
// carries it.
type factKey string

// Facts that a joined sentence and a plainer one can both state.
const (
	factMemory   factKey = "memory"
	factLiveness factKey = "liveness"
	// factCauseTeaser marks the Community sentence that tells only the
	// category of the cause (causeTeaser).
	factCauseTeaser factKey = "cause teaser"
)

// sentence is one finished sentence of a note.
type sentence struct {
	part   part
	weight float64
	text   string
	// fact is the fact this sentence states alone; it is dropped when
	// another sentence carries it.
	fact factKey
	// carries lists the facts this sentence states along with its own
	// point, so the plainer sentences for them stay silent.
	carries []factKey
	// keepCase marks a sentence that starts with a resource's own name,
	// which keeps its case even when the name is also a kind word
	// ("storage").
	keepCase bool
	// extra marks a proof that says why the change breaks things: it does
	// not use up one of the maxProof places.
	extra bool
	// shortSwap, on a lead, replaces its first text with its second in
	// the message's Short only (see startShortSwap).
	shortSwap [2]string
	// saysWhy marks a lead that states why, and reason a sentence that
	// does so for a lead that does not (see short.go).
	saysWhy bool
	// short is the sentence as a one-line message says it, when text is
	// too long for one.
	short string
	// cut is the sentence without its quote, for a one-line message the
	// whole sentence does not fit in.
	cut    string
	reason shortReason
}

// sentenceWriter turns one type of fact into sentences. It returns
// nothing when the case has no such fact.
type sentenceWriter func(caseFacts) []sentence

// noteWriters are the fact writers of a first message, one per fact
// type. Adding a fact means adding a writer here.
var noteWriters = []sentenceWriter{
	unclearSentences,
	checkedSentences,
	explains(gateSentences),
	explains(leftoverLoudSentences),
	changeSentences,
	blastSentences,
	explainsQuoted(causeProofSentences),
	notStatedSentences,
	youngNodeSentences,
	explains(refusalSentences),
	explains(pullLoginSentences),
	servingCertSentences,
	revisionDiffSentences,
	configVersionSentences,
	changesBeforeSentences,
	previousFailsSentences,
	windowSentences,
	wakeSentences,
	explains(errorSentences),
	explains(probeLogSentences),
	explains(probeFailureSentences),
	logBurstSentences, sharedBackendSentences, explains(loggedCallSentences),
	explains(logMissingSentences),
	gatewaySentences,
	slowSentences,
	explains(nodeWhySentences),
	explains(calledServiceSentences),
	explains(missingEnvSentences),
	explains(createErrorSentences),
	buildUpSentences,
	explains(targetPortSentences),
	explains(serverConfigSentences),
	explains(missingServiceSentences),
	explains(readinessFlapSentences),
	usageSentences, releaseNumberSentences,
	claimQuotaSentences,
	volumeInodeSentences,
	volumeCrashSentences,
	nodeOOMSentences,
	explains(archSentences),
	explains(ipExhaustedSentences),
	explains(agentQuoteSentences),
	explains(preemptedSentences),
	explains(graceKillSentences),
	memorySentences,
	sizingSentences,
	evictionSentences,
	howFailedSentences,
	explains(livenessStartSentences),
	explains(livenessCascadeSentences),
	explains(throttleSentences),
	baselineSentences,
	jobRunSentences,
	scaledZeroSentences,
	provisionSentences,
	explains(provisionerSentences),
	explains(claimClassSentences),
	explains(schedulerSentences),
	fitSentences,
	autoscalerSentences,
	consequenceSentences,
	riskSentences,
	whySentences,
	evidenceSentences,
	impactSentences,
	reachSentences,
	servesSentences,
	unverifiedSentences,
	recurrenceSentences,
	placeSentences,
	groupedSentences,
	actionSentences,
	chainLineSentences,
	checkedLineSentences,
	unconfirmedSentences,
}

func writeAll(f caseFacts, writers []sentenceWriter) []sentence {
	var out []sentence
	for _, write := range writers {
		out = append(out, write(f)...)
	}
	return out
}

// withoutCarried drops the sentences whose fact another sentence
// carries: a fact is said once, in the sentence that joins it to more.
func withoutCarried(sentences []sentence) []sentence {
	carried := map[factKey]bool{}
	for _, s := range sentences {
		for _, fact := range s.carries {
			carried[fact] = true
		}
	}
	var out []sentence
	for _, s := range sentences {
		if s.fact == "" || !carried[s.fact] {
			out = append(out, s)
		}
	}
	return out
}

// arrange orders sentences by part and weight, keeps the strongest
// proof, and drops empty, repeated and carried sentences.
func arrange(sentences []sentence) []sentence {
	sentences = withoutCarried(sentences)
	sort.SliceStable(sentences, func(i, j int) bool {
		if sentences[i].part != sentences[j].part {
			return sentences[i].part < sentences[j].part
		}
		return sentences[i].weight > sentences[j].weight
	})
	seen := map[string]bool{}
	room := proofRoom{quotes: map[string]bool{}}
	var out []sentence
	for _, s := range sentences {
		key := strings.ToLower(strings.TrimSpace(s.text))
		if key == "" || seen[key] {
			continue
		}
		if s.part == partProof && !room.takes(s) {
			continue
		}
		seen[key] = true
		s.text = strings.TrimSpace(s.text)
		if !s.keepCase {
			s.text = capitalKind(s.text)
		}
		out = append(out, s)
	}
	return out
}

// fill sets the narrative fields and the legacy Title and Lines from
// arranged sentences; the first sentence is the lead. The action stays
// out of Lines because legacy renderers show Steps already.
func fill(msg *notification.Message, marker string, sentences []sentence) {
	msg.Marker = marker
	if len(sentences) == 0 {
		return
	}
	texts := make([]string, 0, len(sentences))
	msg.Lines = nil
	note := marker
	for i, s := range sentences {
		sentences[i].text = settleStop(s.text)
		// Every plain field writes a quotation with double quotes; only
		// the rich lines (Doc) keep the quote runes to find its ends.
		text := plainQuotes(sentences[i].text)
		texts = append(texts, text)
		note += noteGap(s.part, previousPart(sentences, i)) + text
		if i > 0 && s.part != partAction && s.part != partHint {
			msg.Lines = append(msg.Lines, text)
		}
	}
	msg.Title = texts[0]
	msg.Short = shortText(*msg, sentences)
	msg.Note = note
	msg.Doc = docOf(*msg, marker, sentences)
}

// previousPart is the part of the sentence before i, or the lead.
func previousPart(sentences []sentence, i int) part {
	if i == 0 {
		return partLead
	}
	return sentences[i-1].part
}

// noteGap separates a sentence from the one before it in Note. The
// checked line starts a new line so it is not read as part of the
// command that ends the action.
func noteGap(p, before part) string {
	if p == partChecked || p == partHint || p == partGrouped ||
		before == partGrouped {
		return "\n"
	}
	return " "
}

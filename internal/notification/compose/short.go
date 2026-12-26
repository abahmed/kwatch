package compose

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/notification"
)

// This file builds the Short: the lead, and where the lead says what
// happened but not why, the one sentence of the note that does. Writers
// mark those sentences; nothing here reads their words.

// shortReason ranks a sentence as an answer to "why".
type shortReason uint8

const (
	noReason shortReason = iota
	// reasonCategory names a kind of cause without quoting anything.
	reasonCategory
	// reasonWords are the program's or the cluster's own words.
	reasonWords
	// reasonCause states a cause.
	reasonCause
)

const (
	// maxShort bounds a Short that carries a second sentence.
	maxShort = 200
	// minShortQuote is the least of a quote worth showing.
	minShortQuote = 30
)

// explains marks what a writer says as a reason: a cause sentence as a
// cause, a proof as the words behind it.
func explains(write sentenceWriter) sentenceWriter {
	return func(f caseFacts) []sentence {
		out := write(f)
		for i := range out {
			if out[i].reason != noReason {
				continue
			}
			switch out[i].part {
			case partCause:
				out[i].reason = reasonCause
			case partProof:
				out[i].reason = reasonWords
			}
		}
		return out
	}
}

// explainsQuoted marks only the proofs that quote something.
func explainsQuoted(write sentenceWriter) sentenceWriter {
	return func(f caseFacts) []sentence {
		out := write(f)
		for i := range out {
			for _, seg := range segmentsOf(out[i].text) {
				if seg.quoted {
					out[i].reason = reasonWords
				}
			}
		}
		return out
	}
}

// shortText is the Short of msg with its arranged sentences. A resolve,
// a lead that says why, and a note with no reason keep the lead alone.
func shortText(msg notification.Message, sentences []sentence) string {
	lead := msg.Marker + " " + shortOf(sentences[0])
	if msg.Resolved() || sentences[0].saysWhy {
		return lead
	}
	var best sentence
	for _, s := range sentences[1:] {
		if s.reason > best.reason && !restatesLead(s.text) {
			best = s
		}
	}
	room := maxShort - utf8.RuneCountInString(lead) - 1
	if best.reason == noReason {
		return lead
	}
	if tail := shortTail(best, room); tail != "" {
		return lead + " " + tail
	}
	return lead
}

// shortTail writes the reason in at most room runes. Words that only
// fit whole without their introduction lose the introduction: the end of
// an error line often says the most.
func shortTail(best sentence, room int) string {
	text := cmp.Or(best.short, best.text)
	tail := fitTail(text, room)
	if tail == "" && best.cut != "" {
		tail = fitTail(best.cut, room)
	}
	if tail == "" {
		return fitWords(text, room)
	}
	if best.reason == reasonWords && strings.HasSuffix(tail, `…".`) {
		return cmp.Or(wholeWords(text, room), tail)
	}
	return tail
}

// wholeWords is fitWords when dropping the introduction loses nothing
// and tells the error to its end: an introduction that is a sentence of
// its own ("14 pods can't start on 3 nodes.") is a fact, and a few words
// left of a wrapped error do not say what failed.
func wholeWords(text string, room int) string {
	before, _, _ := strings.Cut(text, quoteOpen)
	words := fitWords(text, room)
	if strings.Contains(before, ". ") || strings.HasSuffix(words, `…".`) ||
		utf8.RuneCountInString(words) < minShortQuote+len(`It reports "".`) {
		return ""
	}
	return words
}

// shortOf is the lead as the message's Short says it.
func shortOf(lead sentence) string {
	text := lead.text
	if swap := lead.shortSwap; swap[0] != "" {
		text = settleStop(strings.Replace(text, swap[0], swap[1], 1))
	}
	return plainQuotes(text)
}

// boilerplate are Kubernetes' notes that only say again what the lead
// of such a finding already says.
var boilerplate = []string{
	"Kubelet stopped posting node status",
	"Job has reached the specified backoff limit",
}

// restatesLead reports a sentence whose every quote is such a note.
func restatesLead(text string) bool {
	quotes, repeats := 0, 0
	for _, seg := range segmentsOf(text) {
		if !seg.quoted {
			continue
		}
		quotes++
		if slices.Contains(boilerplate, strings.TrimRight(seg.text, ". ")) {
			repeats++
		}
	}
	return quotes > 0 && quotes == repeats
}

// fitTail writes a sentence on one line in at most room runes. A quote
// too long is cut inside its quotes; empty when too little would stay.
func fitTail(text string, room int) string {
	full := oneShortLine(plainQuotes(text))
	if utf8.RuneCountInString(full) <= room {
		return full
	}
	before, rest, ok := strings.Cut(text, quoteOpen)
	quote, _, closed := strings.Cut(rest, quoteClose)
	if !ok || !closed {
		return clipWords(full, room)
	}
	// The quote marks, the ellipsis and the full stop take four.
	left := room - utf8.RuneCountInString(before) - 4
	if left < minShortQuote {
		return ""
	}
	return oneShortLine(before + `"` + clipWords(quote, left+1) + `".`)
}

// fitWords is fitTail for a sentence whose introduction leaves no room:
// how the words are introduced matters less than the words, and in those
// the end of an error a gRPC call wraps says the most.
func fitWords(text string, room int) string {
	_, rest, ok := strings.Cut(text, quoteOpen)
	quote, _, closed := strings.Cut(rest, quoteClose)
	if !ok || !closed {
		return ""
	}
	if i := strings.LastIndex(quote, grpcReason); i >= 0 {
		quote = quote[i+len(grpcReason):]
	}
	if strings.HasSuffix(quote, "…") &&
		utf8.RuneCountInString(quote) < minShortQuote {
		return ""
	}
	return fitTail("It reports "+quoteOpen+quote+quoteClose+".", room)
}

// grpcReason precedes the message of an error a gRPC call returned.
const grpcReason = " desc = "

func oneShortLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// clipWords cuts text to at most n runes, at a word when one is near.
func clipWords(text string, n int) string {
	runes := []rune(oneShortLine(text))
	if len(runes) <= n {
		return string(runes)
	}
	if n < minShortQuote {
		return ""
	}
	cut := string(runes[:n-1])
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:.(") + "…"
}

// startOnlyLead adds what a "has never worked" lead leaves out: the
// cause in the workload's own settings, or the check that kills it.
func startOnlyLead(f caseFacts) []sentence {
	if f.community || !creationInLead(f) {
		return nil
	}
	if ownCause(f.p.Cause) && !ownLogCause(f.p.Cause) {
		words := causeWordsFor(f.p.Cause)
		prefix := "Cause: "
		if certaintyOf(f.p.Cause) != certaintyHigh {
			prefix = LikelyCausePrefix
		}
		return []sentence{{part: partCause, weight: 90,
			reason: reasonCause, text: prefix + words + "."}}
	}
	if f.ok && f.lead.Reason == reasons.LivenessKilled {
		return []sentence{{part: partCause, weight: 80,
			reason: reasonCause, text: "Its liveness check " +
				probeAnswer(f.lead) +
				", so the kubelet keeps restarting it."}}
	}
	return nil
}

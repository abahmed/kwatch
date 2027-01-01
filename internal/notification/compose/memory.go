package compose

import (
	"fmt"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/notification"
)

// weightMemory ranks what a killed container used: it is the direct
// proof of an OOM kill, below a blamed change.
const weightMemory = 0.65

// memoryAdvice is the step that goes with a kill whose use is known.
const memoryAdvice = "Raise the memory limit above the observed peak, " +
	"or find what uses the memory"

// memoryBetweenAdvice is the step when the observed peak stayed below
// the limit: the kill came from use that no reading caught.
const memoryBetweenAdvice = "Memory reached the %s limit between " +
	"samples; find what spikes memory or raise the limit"

// memoryUnknownAdvice is the step that points at no peak.
const memoryUnknownAdvice = "Find what spikes memory, or raise the " +
	"memory limit"

// memoryStepText words the step so that it never points at a peak below
// the limit that was hit.
func memoryStepText(m detection.Finding) string {
	limit := evidence(m, detection.EvidenceMemoryLimit)
	peak := mebibytes(evidence(m, detection.EvidenceMemoryPeak))
	if peak <= 0 {
		return memoryUnknownAdvice
	}
	if peak >= mebibytes(limit) {
		return memoryAdvice
	}
	if evidence(m, detection.EvidenceOOMKind) != "its own memory limit" {
		return memoryUnknownAdvice
	}
	return fmt.Sprintf(memoryBetweenAdvice, limit)
}

// memorySentences say what an OOM-killed container used, from the
// memory history its finding carries. They describe the past only, and
// say nothing when the finding has no such history.
func memorySentences(f caseFacts) []sentence {
	if _, _, byNode := nodeKill(f.members); byNode {
		return nil
	}
	for _, m := range f.members {
		if m.Reason != reasons.OOMKilled {
			continue
		}
		if text := memoryText(m); text != "" {
			return []sentence{{part: partProof, weight: weightMemory,
				text: text, fact: factMemory}}
		}
	}
	return nil
}

// memoryText picks the most telling fact: a kill right after starting,
// else a jump in the last readings, else a steady climb, else the peak
// against the limit.
func memoryText(m detection.Finding) string {
	limit := evidence(m, detection.EvidenceMemoryLimit)
	if quick := evidence(m, detection.EvidenceKilledAfter); quick != "" {
		if limit == "" {
			return "It was killed within " + quick + " of starting."
		}
		return "It hit its " + limit + " memory limit within " + quick +
			" of starting."
	}
	if jump := evidence(m, detection.EvidenceMemoryJump); jump != "" {
		return "Its memory jumped from " + jump + " before the kill."
	}
	if rise := evidence(m, detection.EvidenceMemoryRise); rise != "" {
		return "Its memory rose steadily from " + humanizeText(rise) +
			" before the kill."
	}
	if flat := evidence(m, detection.EvidenceMemoryFlat); flat != "" {
		return "Its memory stayed " + humanizeText(flat) +
			" before the kill."
	}
	if runs := runsSentence(evidence(m,
		detection.EvidenceMemoryRuns)); runs != "" {
		return runs
	}
	peak := evidence(m, detection.EvidenceMemoryPeak)
	switch {
	case peak == "", sizingText(m) != "":
		// The sizing sentence states the peak against the limit.
		return ""
	case limit == "":
		return "It used " + peak + " at peak in the last 24 hours."
	}
	return "It was killed at its " + limit + " memory limit; it used " +
		peak + " at peak in the last 24 hours."
}

// memorySteps is the advice for a kill whose memory use is known.
func memorySteps(s detection.Finding) []notification.Step {
	if s.Reason != reasons.OOMKilled ||
		evidence(s, detection.EvidenceKilledByNode) != "" ||
		(evidence(s, detection.EvidenceMemoryPeak) == "" &&
			evidence(s, detection.EvidenceKilledAfter) == "") {
		return nil
	}
	return []notification.Step{{Text: memoryStepText(s)}}
}

// runsSentence words where the last runs ended: "3 runs, each near
// 510Mi" becomes "Its last 3 runs each ended near 510Mi."
func runsSentence(runs string) string {
	count, rest, ok := strings.Cut(runs, ", ")
	if !ok {
		return ""
	}
	if near, ok := strings.CutPrefix(rest, "each "); ok {
		return "Its last " + count + " each ended " + near + "."
	}
	return "Its last " + count + " ended " + rest + "."
}

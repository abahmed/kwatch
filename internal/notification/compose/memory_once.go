package compose

import (
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// repeatedKillWords are the composer's words for a container whose
// memory kills repeat (summaryRewrites).
const repeatedKillWords = "keeps running out of memory"

// loneKillWords start the words for a container killed by its memory
// limit once, after a long run.
const loneKillWords = "ran out of memory once, after running for "

// factLastRun is how long the run lasted that the last kill ended.
const factLastRun factKey = "last run"

// memoryLimitPath is the setting a memory kill reaches.
const memoryLimitPath = "resources.limits.memory"

// onceState words a lone memory kill (incident.LoneMemoryKill) for what
// happened: "ran out of memory once, after running for 11 hours".
// "Keeps running out of memory" is for kills that repeat; any other
// state is kept.
func onceState(f detection.Finding, state string) string {
	if state != repeatedKillWords || !incident.LoneMemoryKill(f) {
		return state
	}
	return loneKillWords + spokenSeconds(evidence(f,
		detection.EvidenceRanFor))
}

// leadCarries are the facts a lead states besides the state: the length
// of the last run, when the lead words a lone kill.
func leadCarries(text string) []factKey {
	if strings.Contains(text, loneKillWords) {
		return []factKey{factLastRun}
	}
	return nil
}

// howFailedFact is the fact a how-it-failed sentence states alone: for
// the lead's own lone kill, the length of the last run, and nothing
// else, as one restart gives no span.
func howFailedFact(m detection.Finding, name string) factKey {
	if name != "" || !incident.LoneMemoryKill(m) {
		return ""
	}
	return factLastRun
}

// limitPlaceBacked reports a failure's place that the record backs. A
// memory limit is backed by kills that repeat (explain.OOMRepeatedKills)
// or by a reading at the limit (explain.LimitHitShare). A kill below
// that shows no need above the limit, so raising it is no fix kwatch
// can name; the memory steps say what to look at instead. A finding
// with no restart count or no readable limit keeps its place.
func limitPlaceBacked(m detection.Finding) bool {
	if m.Place == nil || m.Place.Path != memoryLimitPath {
		return true
	}
	restarts, err := strconv.Atoi(evidence(m, "restarts"))
	limit := mebibytes(m.Place.Value)
	if err != nil || restarts >= explain.OOMRepeatedKills || limit <= 0 {
		return true
	}
	peak := mebibytes(evidence(m, detection.EvidenceMemoryPeak))
	return peak >= explain.LimitHitShare*limit
}

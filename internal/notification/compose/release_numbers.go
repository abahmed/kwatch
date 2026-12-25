package compose

import (
	"math"
	"strconv"
)

// releaseNumberSentences put what a pod measures since the last release
// beside what it measured before. They state numbers and no cause.
func releaseNumberSentences(f caseFacts) []sentence {
	n := f.release
	if n == nil {
		return nil
	}
	var parts []string
	if m := n.Memory; m != nil {
		parts = append(parts, "uses "+memoryWords(m.After)+
			" of memory (was "+memoryWords(m.Before)+")")
	}
	if t := n.Throttled; t != nil {
		parts = append(parts, "is throttled "+rateWords(t.After)+
			"% of the time (was "+rateWords(t.Before)+"%)")
	}
	if e := n.Errors; e != nil {
		parts = append(parts, "logs "+rateWords(e.After)+
			" error lines a minute (was "+rateWords(e.Before)+")")
	}
	if len(parts) == 0 {
		return nil
	}
	return []sentence{{part: partProof, weight: weightUsage, extra: true,
		text: endSentence("Since its release at " +
			n.Since.UTC().Format("15:04") + " UTC" +
			", each pod " + joinAnd(parts, len(parts)))}}
}

// memoryWords writes bytes in the unit limits are written in.
func memoryWords(bytes float64) string {
	const mi = 1 << 20
	if bytes >= 1024*mi {
		return rateWords(bytes/(1024*mi)) + "Gi"
	}
	return strconv.Itoa(int(math.Round(bytes/mi))) + "Mi"
}

// rateWords writes a number with one decimal at most.
func rateWords(n float64) string {
	return strconv.FormatFloat(math.Round(n*10)/10, 'f', -1, 64)
}

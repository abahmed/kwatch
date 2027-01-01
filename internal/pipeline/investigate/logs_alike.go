package investigate

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
)

// factAlike labels the pods whose logs repeat a section already read:
// their output is not shown again, and the section counts them.
const factAlike = "Same output in"

// alikeSections are the indexes, in the sections read so far, of the
// sections a pod's sections repeat, when every one of them has a
// signature (sectionSignature) read before. first maps a signature to
// the section that first carried it.
func alikeSections(
	pending []incident.Section, first map[string]int,
) ([]int, bool) {
	var out []int
	for _, sec := range pending {
		sig := sectionSignature(sec)
		i, known := first[sig]
		if sig == "" || !known {
			return nil, false
		}
		if !slices.Contains(out, i) {
			out = append(out, i)
		}
	}
	return out, len(out) > 0
}

// noteFirst records the signatures of a pod's sections, about to be
// added at offset, that were not read before.
func noteFirst(
	pending []incident.Section, first map[string]int, offset int,
) {
	for i, sec := range pending {
		sig := sectionSignature(sec)
		if _, known := first[sig]; sig != "" && !known {
			first[sig] = offset + i
		}
	}
}

// noteAlike adds pod to the pods whose logs repeat sec.
func noteAlike(sec *incident.Section, pod string) {
	for i, f := range sec.Facts {
		if f.Label == factAlike {
			sec.Facts[i].Value += ", " + pod
			return
		}
	}
	sec.Facts = append(sec.Facts,
		incident.SectionFact{Label: factAlike, Value: pod})
}

// alikePods are the pods whose logs repeat s.
func alikePods(s incident.Section) []string {
	for _, f := range s.Facts {
		if f.Label == factAlike {
			return strings.Split(f.Value, ", ")
		}
	}
	return nil
}

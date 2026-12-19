package explain

import "math"

// bestMatch is the covered row with the highest prior. Rows of equal
// prior go to the one that reads the candidate's own failing parts (its
// pods' containers, evidence it holds itself) over one reached through
// what depends on it, then to the one that explains more of the
// candidate's failures, then to the one whose effect names fewer
// modes (evidence specific to what failed over a catch-all of pod
// failures), and only then to the first failure by key: which row
// names a cause must not depend on what the failing objects are called.
func (c *candidate) bestMatch() coverage {
	direct := c.direct()
	reach := make(map[string]int, len(direct))
	for _, effect := range direct {
		reach[c.covers[effect].match.row.Name]++
	}
	var best coverage
	for _, effect := range direct {
		how := c.covers[effect]
		if best.chain == nil || outranks(how, best, reach) {
			best = how
		}
	}
	return best
}

// outranks reports whether how beats best: a higher prior, or the same
// prior and own evidence, or both the same and a row that covers more
// failures (reach by row name), or both the same and a narrower effect.
func outranks(how, best coverage, reach map[string]int) bool {
	a, b := how.match.row, best.match.row
	switch {
	case a.Prior != b.Prior:
		return a.Prior > b.Prior
	case ownPart(how) != ownPart(best):
		return ownPart(how)
	case reach[a.Name] != reach[b.Name]:
		return reach[a.Name] > reach[b.Name]
	}
	return effectBreadth(a) < effectBreadth(b)
}

// effectBreadth is how many modes a row's effect accepts: a row that
// names one failure (a workload that never turned ready) is more
// specific evidence than one that accepts every pod failure. A row
// with no listed modes accepts any and is the broadest.
func effectBreadth(row Row) int {
	if len(row.Effect.Modes) == 0 {
		return math.MaxInt
	}
	return len(row.Effect.Modes)
}

// ownPart reports a coverage read from a part of the candidate itself:
// a failure of the candidate's own pods or containers, not the candidate
// as the effect and not a failure reached through a link.
func ownPart(how coverage) bool {
	return how.link == LinkSelf && len(how.chain) > 1
}

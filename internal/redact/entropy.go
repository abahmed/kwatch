package redact

import (
	"strings"

	"github.com/abahmed/kwatch/internal/metrics"
)

const (
	minCandidate = 24
	minHex       = 32
	minAlnum     = 28
	hexFloor     = 3.0
	urlFloor     = 4.0
	mixedFloor   = 4.2
	// shortFactor caps the floor of a short token: the entropy of n
	// characters cannot pass log2(n).
	shortFactor = 0.9
)

// redactEntropy replaces tokens that look like random secrets. It scans
// bytes once, allocates only when something is replaced, and returns the
// input itself when nothing is.
func redactEntropy(s string, st *settings) string {
	if len(s) < minCandidate {
		return s
	}
	w := spanWriter{s: s}
	for i := 0; i < len(s); {
		if classTab[s[i]]&fCandidate == 0 && !percentAt(s, i) {
			i++
			continue
		}
		j := runEnd(s, i)
		if j-i >= minCandidate {
			scanRun(&w, st, i, j)
		}
		i = j
	}
	return w.finish()
}

func isHexByte(c byte) bool { return classTab[c]&fHex != 0 }

func percentAt(s string, i int) bool {
	return s[i] == '%' && i+2 < len(s) &&
		isHexByte(s[i+1]) && isHexByte(s[i+2])
}

// runEnd is the end of the candidate run that starts at i. "=" ends a run
// unless it is padding: at most two, with no token character after them.
func runEnd(s string, i int) int {
	j := i
	for j < len(s) {
		switch {
		case classTab[s[j]]&fCandidate != 0:
			j++
		case percentAt(s, j):
			j += 3
		default:
			return padEnd(s, j)
		}
	}
	return j
}

func padEnd(s string, j int) int {
	k := j
	for k < len(s) && k-j < 2 && s[k] == '=' {
		k++
	}
	if k == j || k < len(s) && classTab[s[k]]&fCandidate != 0 {
		return j
	}
	return k
}

type spanWriter struct {
	s    string
	b    strings.Builder
	last int
	hits int
}

func (w *spanWriter) replace(start, end int) {
	if w.hits == 0 {
		w.b.Grow(len(w.s))
	}
	w.b.WriteString(w.s[w.last:start])
	w.b.WriteString(redacted)
	w.last = end
	w.hits++
}

func (w *spanWriter) finish() string {
	if w.hits == 0 {
		return w.s
	}
	w.b.WriteString(w.s[w.last:])
	r := metrics.DefaultRegistry()
	r.RedactedValues.Add(int64(w.hits))
	r.RedactedEntropy.Add(int64(w.hits))
	return w.b.String()
}

// scanRun judges one run. A run that is a path is judged segment by
// segment; any other run is one token.
func scanRun(w *spanWriter, st *settings, i, j int) {
	run := w.s[i:j]
	if strings.IndexByte(run, '/') < 0 || !pathLike(run) {
		judge(w, st, i, j)
		return
	}
	start := i
	for k := i; k <= j; k++ {
		if k == j || w.s[k] == '/' {
			judge(w, st, start, k)
			start = k + 1
		}
	}
}

// pathLike reports a file path or URL path: it starts with "/", or most
// of its segments are plain lower-case words.
func pathLike(run string) bool {
	if run[0] == '/' || run[0] == '.' || run[0] == '~' {
		return true
	}
	plain, total, start := 0, 0, 0
	for k := 0; k <= len(run); k++ {
		if k < len(run) && run[k] != '/' {
			continue
		}
		if k > start {
			total++
			if plainSegment(run[start:k]) {
				plain++
			}
		}
		start = k + 1
	}
	return plain*2 >= total
}

func plainSegment(seg string) bool {
	for i := 0; i < len(seg); i++ {
		if classTab[seg[i]]&fUpper != 0 {
			return false
		}
	}
	return true
}

// judge trims dots, applies the keep-list and the entropy rules to
// s[i:j], and records a hit.
func judge(w *spanWriter, st *settings, i, j int) {
	for i < j && w.s[i] == '.' {
		i++
	}
	for j > i && w.s[j-1] == '.' {
		j--
	}
	if j-i < minCandidate {
		return
	}
	tok := w.s[i:j]
	p := profileOf(tok)
	if keepToken(w.s, i, tok, &p) || !looksRandom(&p) || st.allowed(tok) {
		return
	}
	if strings.HasPrefix(tok, certPrefix) && !holdsPrivateKey(tok) {
		return
	}
	w.replace(i, j)
}

// looksRandom applies the per-charset length, class and entropy rules.
func looksRandom(p *profile) bool {
	if p.hexOnly && (p.hexLower || p.hexUpper) {
		return p.n >= minHex && p.digit > 0 && p.lower+p.upper > 0 &&
			p.entropy() >= capFloor(hexFloor, p.n)
	}
	if p.classes() < 3 || p.digit == 0 || p.maxRepeat > 4 ||
		p.wordy() || p.nameLike() {
		return false
	}
	floor := mixedFloor
	switch {
	case p.sym == 0:
		if p.n < minAlnum {
			return false
		}
	case p.urlSafeOnly:
		floor = urlFloor
	}
	return p.entropy() >= capFloor(floor, p.n)
}

func capFloor(floor float64, n int) float64 {
	limit := shortFactor * nlog2n(n) / float64(n)
	if limit < floor {
		return limit
	}
	return floor
}

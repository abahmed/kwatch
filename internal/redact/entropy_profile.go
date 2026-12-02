package redact

import "math"

// profile is what one pass over a candidate token learns about it.
type profile struct {
	n                        int
	lower, upper, digit, sym int
	urlSafeOnly              bool
	hexOnly, hexDash         bool
	hexLower, hexUpper       bool
	maxRepeat                int
	maxLower                 int
	lowerRuns, lowerLen      int
	upperRuns, upperLen      int
	counts                   [128]uint16
}

func profileOf(t string) (p profile) {
	p.n = len(t)
	p.urlSafeOnly, p.hexOnly, p.hexDash = true, true, true
	p.hexLower, p.hexUpper = true, true
	var prev byte
	rep, lrun, urun := 0, 0, 0
	for i := 0; i < len(t); i++ {
		c := t[i]
		f := classTab[c]
		p.counts[c&127]++
		if c == prev {
			rep++
		} else {
			rep = 1
		}
		prev = c
		if rep > p.maxRepeat {
			p.maxRepeat = rep
		}
		lrun, urun = p.classify(c, f, lrun, urun)
	}
	p.lowerLen += lrun
	p.upperLen += urun
	if lrun > 0 {
		p.lowerRuns++
	}
	if urun > 0 {
		p.upperRuns++
	}
	return p
}

func (p *profile) classify(c, f uint8, lrun, urun int) (int, int) {
	p.countClass(c, f)
	if f&fLower != 0 {
		lrun++
		if lrun > p.maxLower {
			p.maxLower = lrun
		}
	} else if lrun > 0 {
		p.lowerRuns++
		p.lowerLen += lrun
		lrun = 0
	}
	if f&fUpper != 0 {
		urun++
	} else if urun > 0 {
		p.upperRuns++
		p.upperLen += urun
		urun = 0
	}
	return lrun, urun
}

// countClass counts c in its character class and clears the shape flags
// it rules out.
func (p *profile) countClass(c, f uint8) {
	switch {
	case f&fLower != 0:
		p.lower++
		p.letterHex(f, &p.hexUpper)
	case f&fUpper != 0:
		p.upper++
		p.letterHex(f, &p.hexLower)
	case f&fDigit != 0:
		p.digit++
	default:
		p.sym++
		p.hexOnly = false
		p.urlSafeOnly = p.urlSafeOnly && (c == '-' || c == '_')
		p.hexDash = p.hexDash && c == '-'
	}
}

// letterHex clears the case flag a hex letter rules out, or the hex
// flags for a letter outside a-f.
func (p *profile) letterHex(f uint8, caseFlag *bool) {
	if f&fHex != 0 {
		*caseFlag = false
	} else {
		p.notHex()
	}
}

// entropy is the Shannon entropy of the token in bits per character.
func (p *profile) entropy() float64 {
	sum := 0.0
	for _, c := range p.counts {
		if c > 1 {
			sum += nlog2n(int(c))
		}
	}
	return math.Log2(float64(p.n)) - sum/float64(p.n)
}

// wordy reports a token made of words: identifiers, hostnames, names.
func (p *profile) wordy() bool {
	return p.lowerRuns > 0 && p.lowerLen >= 4*p.lowerRuns ||
		p.upperRuns > 0 && p.upperLen >= 4*p.upperRuns
}

func (p *profile) classes() int {
	n := 0
	for _, v := range []int{p.lower, p.upper, p.digit, p.sym} {
		if v > 0 {
			n++
		}
	}
	return n
}

func (p *profile) notHex() {
	p.hexOnly, p.hexLower, p.hexUpper, p.hexDash = false, false, false, false
}

// nameLike reports lower-case names with a real word in them: pod names,
// bucket names, hostnames. Tokens with a capital letter are not names.
func (p *profile) nameLike() bool { return p.upper == 0 && p.maxLower >= 5 }

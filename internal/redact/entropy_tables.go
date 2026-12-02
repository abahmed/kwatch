package redact

import "math"

const (
	fLower uint8 = 1 << iota
	fUpper
	fDigit
	fSym
	fHex
)

const fCandidate = fLower | fUpper | fDigit | fSym

// classTab classifies a byte: letters, digits, and the symbols of base64,
// base64url and dotted tokens. "=" is handled by the scanner.
var classTab = buildClassTab()

func buildClassTab() (t [256]uint8) {
	for c := 'a'; c <= 'z'; c++ {
		t[c] |= fLower
	}
	for c := 'A'; c <= 'Z'; c++ {
		t[c] |= fUpper
	}
	for c := '0'; c <= '9'; c++ {
		t[c] |= fDigit | fHex
	}
	for _, c := range "abcdefABCDEF" {
		t[c] |= fHex
	}
	for _, c := range "+/_.~-" {
		t[c] |= fSym
	}
	return t
}

// clog2 holds n*log2(n), so a Shannon sum needs no logarithm.
var clog2 = buildCLog2()

const clog2Size = 4097

func buildCLog2() []float64 {
	t := make([]float64, clog2Size)
	for n := 2; n < clog2Size; n++ {
		t[n] = float64(n) * math.Log2(float64(n))
	}
	return t
}

func nlog2n(n int) float64 {
	if n < clog2Size {
		return clog2[n]
	}
	return float64(n) * math.Log2(float64(n))
}

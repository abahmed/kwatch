package compose

// proofRoom counts the proof sentences of a note and what they quote.
type proofRoom struct {
	quotes map[string]bool
	taken  int
}

// takes reports whether the note has a place for s, and gives it one.
func (r *proofRoom) takes(s sentence) bool {
	if r.taken == maxProof && !s.extra || repeatsQuote(r.quotes, s.text) {
		return false
	}
	if !s.extra {
		r.taken++
	}
	return true
}

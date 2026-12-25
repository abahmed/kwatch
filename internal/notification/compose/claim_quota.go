package compose

// claimQuotaSentences put the storage quota beside a volume claim that
// does not exist: what is left of it is the largest claim it lets in.
func claimQuotaSentences(f caseFacts) []sentence {
	q := f.claimQuota
	if q == nil {
		return nil
	}
	text := "Quota " + q.Quota + " refuses any claim over " +
		memoryWords(max(0, q.Hard-q.Used)) + " there"
	if !claimMissing(f.p.Cause) {
		// Nothing else says so.
		text = "Claim " + q.Claim + " does not exist. " + text
	}
	if !q.RefusedAt.IsZero() {
		text += "; the API server last refused to create a claim at " +
			q.RefusedAt.UTC().Format("15:04") + " UTC"
	}
	return []sentence{{part: partProof, weight: weightClaimClass,
		extra: true, text: endSentence(text)}}
}

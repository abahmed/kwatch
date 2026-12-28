package compose

// partsSentences say, in a reminder, which workloads of the incident are
// back and which are not: "Healthy again: api and cart. Still failing:
// orders."
func partsSentences(f caseFacts) []sentence {
	parts := f.p.Pending.Parts()
	if parts == nil {
		return nil
	}
	return []sentence{{part: partHistory, text: "Healthy again: " +
		nameList(f.p.Root, parts.Recovered) + ". Still failing: " +
		nameList(f.p.Root, parts.Failing) + "."}}
}

package compose

import "github.com/abahmed/kwatch/internal/rootcause/explain"

// The row and proof that read metrics from the cluster's metrics
// backend are worded here, apart from the tables of the older rows. A
// proof that only speaks against a cause needs no words: writers show
// supporting proof only.
func init() {
	causeWords[explain.RuleCalledServiceBackendsSaturated] = causeWording{
		words: "is saturated: its pods are ready but cannot keep up"}
	causeCategories[explain.RuleCalledServiceBackendsSaturated] =
		categoryDependency
	proofPhrases[explain.ProofSaturated] = "its metrics show it " +
		"saturated while the incident lasted and not before"
}

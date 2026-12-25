package compose

import "github.com/abahmed/kwatch/internal/rootcause/explain"

// The proofs a check between two close causes gives
// (explain.scoreChecked). The ones that speak against a cause need no
// words.
func init() {
	proofPhrases[explain.ProofLogNamesChange] = "the log names what " +
		"it changed"
	proofPhrases[explain.ProofOwnError] = "its own log shows an error"
	proofPhrases[explain.ProofNoAnswer] = "it does not answer kwatch either"
}

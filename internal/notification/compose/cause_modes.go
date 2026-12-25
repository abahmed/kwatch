package compose

import (
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// modalRows blame an object that is missing or was edited, such as a
// Secret, a ConfigMap or a volume claim.
// What is wrong with it depends on the mode that matched, so the words
// follow the mode, not the row.
var modalRows = map[string]bool{
	explain.RuleConfigMissingOrChanged:       true,
	explain.RuleConfigMapMissingOrChanged:    true,
	explain.RuleRunConfigMapMissingOrChanged: true,
	explain.RuleRunSecretMissingOrChanged:    true,
	explain.RuleRegistryRefuses:              true,
	claimRow:                                 true,
}

// claimRow is the row that blames a volume claim. In the modes modalWords
// does not know, the claim exists and "cannot be used".
const claimRow = "claim-not-usable"

// claimMissing reports a cause that blames a volume claim nobody created.
func claimMissing(cause *rootcause.CauseRecord) bool {
	return cause != nil && cause.Rule == claimRow &&
		cause.Mode.Within(explain.ModeMissing)
}

// modalWords say what is wrong with the object a modal row blames. A
// missing or deleted object "does not exist"; an edited one "changed
// shortly before", never "does not exist", whether or not the change
// itself is attached. A cause with no mode (a record from before modes
// were kept) keeps the row's table words.
func modalWords(cause *rootcause.CauseRecord) (string, bool) {
	if !modalRows[cause.Rule] {
		return "", false
	}
	switch {
	case cause.Rule == explain.RuleRegistryRefuses &&
		cause.Mode.Within(explain.ModeImageRemoved):
		return "no longer serves the image these pods pull", true
	case cause.Rule == explain.RuleRegistryRefuses:
		return "", false
	case cause.Mode.Within(explain.ModeMissing),
		cause.Mode.Within(explain.ModeDeleted):
		return "does not exist", true
	case cause.Mode.Within(explain.ModeKeyMissing):
		return "lacks a key the pods read", true
	case cause.Mode.Within(explain.ModeWrongType):
		return "is not a registry login", true
	case cause.Mode.Within(explain.ModeChanged):
		return "changed shortly before", true
	}
	return "", false
}

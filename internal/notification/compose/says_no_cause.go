package compose

import "github.com/abahmed/kwatch/internal/rootcause"

// SaysNoCause reports a cause that a message words as no cause: it
// blames nothing but the subject itself (selfCause), so the lead gives
// the subject's own state, with no "because" and no confidence word
// (selfLead). The scorecard counts such a cause at no confidence level.
func SaysNoCause(cause *rootcause.CauseRecord) bool {
	return selfCause(cause)
}

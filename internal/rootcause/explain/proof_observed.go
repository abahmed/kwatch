package explain

import "github.com/abahmed/kwatch/internal/rootcause"

// rootObserved is the proof of a cause that has no finding, change or
// other proof of its own: what kwatch saw of the root. It is the mode
// that matched the row (a Service that does not exist, a controller
// scaled to zero, a quoted refusal) or, for a workload blamed for
// itself, the symptom it shows. It is recorded so that a stated cause
// always names what it rests on; writers do not word it.
func (s Snapshot) rootObserved(
	c Cause, out rootcause.CauseRecord,
) []rootcause.Proof {
	if len(out.Proof) > 0 || len(out.RootFindings) > 0 ||
		out.Change != nil {
		return nil
	}
	seen := string(c.Mode)
	if seen == "" {
		for _, f := range s.Findings[c.Root] {
			if unhealthy(f) {
				seen = f.Reason
				break
			}
		}
	}
	if seen == "" {
		return nil
	}
	return []rootcause.Proof{{Code: rootcause.ProofRootObserved,
		Fields: []string{seen}, Supports: true,
		Text: c.Root.String() + " shows " + seen}}
}

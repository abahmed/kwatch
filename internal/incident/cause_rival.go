package incident

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// maxCheckedKept bounds the counterfactual checks a cause remembers.
const maxCheckedKept = 3

// annotate adds to a cause record what a message needs to word it
// honestly: the rival cause that scored almost as well, and what the
// counterfactual checks compared the failures with.
func (a *areaPlacer) annotate(record *rootcause.CauseRecord, c explain.Cause) {
	record.Checked = a.checkedTexts(c.Covers, record.Proof)
	for _, alt := range a.area.Alternatives {
		if alt.Root == c.Root || !isExplanation(alt) ||
			!shareFailure(alt.Covers, c.Covers) ||
			(slices.Contains(c.Covers, alt.Root) &&
				len(alt.Changes) == 0) ||
			slices.Contains(c.Chain, alt.Root) ||
			slices.Contains(alt.Chain, c.Root) ||
			isMemberOf(a.s.Model, alt.Root, c.Root) ||
			isServedBy(a.s.Model, alt.Root, c.Root) ||
			explainsOwnPods(a.s.Model, alt, c) ||
			explain.FillsReason(c.Row, alt.Root) ||
			addedAfterIsolation(a.s.Model, alt, c) ||
			a.beganAfterShared(alt, c) {
			// One cause upstream of the other, a group and its own
			// member, a front and its own backend, what keeps the
			// cause's own pods failing, or the scheduling reason the
			// cause's own pods produce, is the same story told at two
			// depths, not a second explanation; nor is a policy that
			// only added traffic to pods another had isolated, nor what
			// began after the failures were under way.
			continue
		}
		// An alternative that outscores the chosen cause is a rival
		// however far above it scores; below it, only within the margin.
		if alt.Raw-c.Raw >= -rootcause.RivalMargin-1e-9 {
			rival := a.s.Record(alt)
			record.Rival = &rival
			// Two answers within the margin are not one answer
			// stated plainly: the score must not read as high.
			record.Score = min(record.Score, rootcause.RivalCap)
		}
		return
	}
}

// isExplanation reports an alternative that blames something. A workload
// failing on its own, or an alternative that no propagation row backs,
// says no outside cause explains the failures; it is not a second
// explanation to hedge with.
func isExplanation(alt explain.Cause) bool {
	return alt.Row != "" && alt.Row != explain.RuleSelf
}

// shareFailure reports two causes that explain some failure in common.
func shareFailure(a, b []inventory.EntityID) bool {
	for _, id := range a {
		if slices.Contains(b, id) {
			return true
		}
	}
	return false
}

// checkedTexts is what the checks compared the failures with, without
// repeats. Checks that gave the chosen cause its own proof come first;
// within each group the order of the failures and of the checks holds.
func (a *areaPlacer) checkedTexts(
	covers []inventory.EntityID, proof []rootcause.Proof,
) []string {
	var own, other []string
	ambiguous := a.ambiguousChecks(covers)
	for _, failure := range covers {
		for _, cmp := range a.area.Trace.Compared[failure] {
			text := strings.TrimSpace(cmp.Text)
			if text != "" {
				text = checkText(text, cmp, ambiguous)
			}
			if text == "" || slices.Contains(own, text) ||
				slices.Contains(other, text) {
				continue
			}
			if slices.ContainsFunc(proof, func(p rootcause.Proof) bool {
				return p.Code == cmp.Code
			}) {
				own = append(own, text)
			} else {
				other = append(other, text)
			}
		}
	}
	return slices.Concat(own, other)[:min(maxCheckedKept,
		len(own)+len(other))]
}

package scenarios

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
)

// metaVerdict is the structured outcome of a replay that the
// metamorphic relations compare: every tracked incident (root, state,
// tier, stated cause rule, root and confidence level, member findings)
// and every decision (action, root, tier, reason, and when it was made
// counted from the log's start). Wording is not part of it. Each line
// goes through back, which maps renamed objects to their original names.
// The lines are sorted: the order decisions were made in the same
// simulated instant is not an outcome.
func metaVerdict(
	result replay.Result, start time.Time, back func(string) string,
) []string {
	out := make([]string, 0, len(result.Incidents)+len(result.Decisions))
	for _, p := range result.Incidents {
		out = append(out, back(metaIncidentLine(p, back)))
	}
	for i, d := range result.Decisions {
		offset := result.Times[i].Sub(start)
		out = append(out, back(metaDecisionLine(d, offset)))
	}
	sort.Strings(out)
	return out
}

// metaIncidentLine lists the members after back, so their order does
// not depend on the names a rename gave them.
func metaIncidentLine(
	p incident.Incident, back func(string) string,
) string {
	members := make([]string, 0, len(p.Members))
	for key := range p.Members {
		members = append(members, back(key.Entity.String())+":"+key.Reason)
	}
	sort.Strings(members)
	return fmt.Sprintf("incident %s state=%s tier=%s superseded=%t "+
		"cause=[%s] members=[%s]", p.Root, p.State, p.Tier,
		p.SupersededBy != "", causeLine(p), strings.Join(members, " "))
}

func metaDecisionLine(d incident.Decision, offset time.Duration) string {
	return fmt.Sprintf("decision +%s action=%d root=%s tier=%s reason=%s",
		offset, d.Action, d.Incident.Root, d.Incident.Tier, d.Reason)
}

// metaDiff lists the lines only one verdict holds, at most limit of
// them, "-" for the baseline and "+" for the transformed run.
func metaDiff(base, got []string, limit int) string {
	count := map[string]int{}
	for _, line := range base {
		count[line]++
	}
	for _, line := range got {
		count[line]--
	}
	var out []string
	for _, line := range metaSortedKeys(count) {
		for ; count[line] > 0; count[line]-- {
			out = append(out, "- "+line)
		}
		for ; count[line] < 0; count[line]++ {
			out = append(out, "+ "+line)
		}
	}
	if len(out) > limit {
		more := len(out) - limit
		out = append(out[:limit], fmt.Sprintf("... %d more", more))
	}
	return strings.Join(out, "\n")
}

func metaSortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// metaEqual reports whether two verdicts hold the same lines.
func metaEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

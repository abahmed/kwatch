package scenarios

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
)

// told is one message people received, as compared: what was done to
// which incident, at what tier, with the headline and the confidence
// people read. Times are left out: the restore grace may move a
// message by the minutes the restored model takes to settle.
type told struct {
	root string
	line string
}

// toldMessages are the messages of results, in delivery order.
func toldMessages(results ...replay.Result) []told {
	var out []told
	for _, r := range results {
		for i, d := range r.Decisions {
			m := r.Messages[i]
			out = append(out, told{
				root: d.Incident.Root.String(),
				line: fmt.Sprintf("%s %s %s %q %q", actionName(d),
					d.Incident.Root, d.Incident.Tier, m.Title,
					m.Confidence),
			})
		}
	}
	return out
}

func actionName(d incident.Decision) string {
	switch d.Action {
	case incident.Announce:
		return "announce"
	case incident.Update:
		return "update"
	case incident.Resolve:
		return "resolve"
	}
	return "summary(" + string(d.Reason) + ")"
}

// toldBy counts the messages of full delivered by at.
func toldBy(full replay.Result, at time.Time) int {
	n := 0
	for _, when := range full.Times {
		if !when.After(at) {
			n++
		}
	}
	return n
}

// compareTold compares the messages of the uninterrupted run with the
// restored run's: the first n must be the same, as the first session
// replays the same log, and so must the rest.
//
// What production legitimately does only because it restarted never
// reaches this list, so nothing is filtered out:
//   - the quiet restart, the restored listing that told nobody
//     anything, is an audit entry (replay.Result.Carried), not a
//     message;
//   - the gap report needs a gap of at least five minutes (the
//     application's minReportableDowntime); this restart has none.
//
// A restored listing that does go out ("kwatch restarted and N
// problems from before are still failing") names restored incidents
// with news, which the uninterrupted run tells otherwise (its own
// announcements, a roll-up, updates), so it is a difference and is
// reported, not allowed.
func compareTold(want, got []told, n int) []divergence {
	var out []divergence
	if diff := diffTold(want[:n], got[:min(n, len(got))]); diff != "" {
		out = append(out, divergence{divergePrefix, diff})
	}
	if len(got) < n {
		return out
	}
	if diff := diffTold(want[n:], got[n:]); diff != "" {
		out = append(out, divergence{divergeMessages, diff})
	}
	return out
}

// diffTold compares two message lists conversation by conversation:
// the order within one incident's messages counts, the interleaving of
// different incidents does not. Empty when they match.
func diffTold(want, got []told) string {
	w, g := byConversation(want), byConversation(got)
	if strings.Join(w, "\n") == strings.Join(g, "\n") {
		return ""
	}
	missing, extra := multisetDiff(w, g)
	if len(missing) == 0 && len(extra) == 0 {
		return "same messages in another order"
	}
	var parts []string
	if len(missing) > 0 {
		parts = append(parts, "not sent after restore: "+
			strings.Join(head(missing, 3), "; "))
	}
	if len(extra) > 0 {
		parts = append(parts, "sent only after restore: "+
			strings.Join(head(extra, 3), "; "))
	}
	return strings.Join(parts, " | ")
}

// byConversation orders messages by incident root, keeping the order
// within one root.
func byConversation(list []told) []string {
	sorted := append([]told(nil), list...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].root < sorted[j].root
	})
	out := make([]string, len(sorted))
	for i, t := range sorted {
		out[i] = t.line
	}
	return out
}

// multisetDiff returns the lines of want missing from got and the
// lines of got not in want, counting repeats.
func multisetDiff(want, got []string) (missing, extra []string) {
	count := map[string]int{}
	for _, line := range got {
		count[line]++
	}
	for _, line := range want {
		if count[line] > 0 {
			count[line]--
			continue
		}
		missing = append(missing, line)
	}
	for _, line := range got {
		if count[line] > 0 {
			count[line]--
			extra = append(extra, line)
		}
	}
	return missing, extra
}

func head(list []string, n int) []string {
	if len(list) <= n {
		return list
	}
	return append(append([]string(nil), list[:n]...),
		fmt.Sprintf("and %d more", len(list)-n))
}

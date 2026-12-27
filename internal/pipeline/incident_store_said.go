package pipeline

import (
	"slices"

	"github.com/abahmed/kwatch/internal/incident"
)

// maxSaidBytes bounds the accounts saved across all incidents. Records
// are pinned in the state file, which never drops an incident, so the
// page's copy of the message is what gives way.
const maxSaidBytes = 4 << 20

// boundSaid clears the account of the records that do not fit in limit
// bytes: open incidents keep theirs before resolved ones, newer before
// older. Only the saved copy changes; the incident keeps its account
// until a restart, and its next message writes it again.
func boundSaid(records []incident.Record, limit int) []incident.Record {
	total := 0
	for _, r := range records {
		total += saidBytes(r.Said)
	}
	if total <= limit {
		return records
	}
	out := slices.Clone(records)
	order := make([]int, len(out))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		x, y := out[a], out[b]
		if xr, yr := x.State == incident.Resolved,
			y.State == incident.Resolved; xr != yr {
			if xr {
				return 1
			}
			return -1
		}
		return y.Said.At.Compare(x.Said.At)
	})
	used := 0
	for _, i := range order {
		if used += saidBytes(out[i].Said); used > limit {
			out[i].Said = incident.Account{}
		}
	}
	return out
}

func saidBytes(a incident.Account) int {
	n := 0
	for _, l := range a.Lines {
		n += len(l.Text)
	}
	return n
}

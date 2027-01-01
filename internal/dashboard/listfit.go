package dashboard

import (
	"encoding/json"
	"unicode/utf8"
)

// minListText is the fewest characters fitItem cuts a text field to.
const minListText = 12

// fitItem shortens the free text of item until its JSON fits
// maxListItemBytes: first what the issues row does not show, then what
// it shows, each time the longest fields down to one length, so one
// long field is cut before a short title or why loses a character.
func fitItem(item IncidentListItem) IncidentListItem {
	for _, fields := range listTextTiers(&item) {
		for {
			over := itemBytes(item) - maxListItemBytes
			if over <= 0 {
				return item
			}
			if !capLongest(fields, over) {
				break
			}
		}
	}
	return item
}

// listTextTiers are item's free-text fields in the order fitItem cuts
// them. The issues row (issuetable.js) never shows the cause (a search
// reads it), who acknowledged it (a tooltip) nor the why while it
// shows the line, which says the same; it shows the title, the object,
// the line, else the why, and the log line.
func listTextTiers(item *IncidentListItem) [2][]*string {
	hidden := []*string{&item.RootCause, &item.AckedBy}
	shown := []*string{&item.Title, &item.Workload, &item.Line,
		&item.LogLine}
	if item.Line != "" {
		hidden = append(hidden, &item.Why)
	} else {
		shown = append(shown, &item.Why)
	}
	return [2][]*string{hidden, shown}
}

// capLongest cuts the longest of fields to one length: the greatest
// that removes at least over bytes, never under minListText runes. It
// reports whether it cut anything.
func capLongest(fields []*string, over int) bool {
	lens := make([]int, len(fields))
	longest := 0
	for i, s := range fields {
		lens[i] = utf8.RuneCountInString(*s)
		longest = max(longest, lens[i])
	}
	limit := minListText
	for c := longest - 1; c > minListText; c-- {
		if cutBytes(lens, c) >= over {
			limit = c
			break
		}
	}
	cut := false
	for i, s := range fields {
		if lens[i] > limit {
			*s, _ = shortText(*s, limit)
			cut = true
		}
	}
	return cut
}

// cutBytes is the least capping fields of lens runes at limit removes
// from their JSON: a cut field keeps limit-1 runes, each one dropped at
// least a byte, and gains a 3-byte "…".
func cutBytes(lens []int, limit int) int {
	n := 0
	for _, l := range lens {
		if l > limit {
			n += l - limit - 2
		}
	}
	return n
}

func itemBytes(item IncidentListItem) int {
	body, err := json.Marshal(item)
	if err != nil {
		return 0
	}
	return len(body)
}

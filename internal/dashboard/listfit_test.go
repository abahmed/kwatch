package dashboard

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fitRow is an active row as the issues list sends it: a short title,
// the line under it (here the why, which Why repeats for the
// tooltip), the log line that proves it, the cause and the object.
func fitRow() IncidentListItem {
	why := "Its memory limit is too low for the work it does."
	return IncidentListItem{ID: "fit", Severity: "notify", State: "open",
		Namespace: "staging", WorkloadKind: "Deployment",
		Title:     "service-a in staging restarts after its memory limit",
		Workload:  "service-a",
		Why:       why,
		Line:      why,
		LogLine:   "[14:38:09 INF] cache warmed with 120000 entries",
		RootCause: "service-a explains 3 failures of its own pods",
		Rev:       "0123456789abcdef"}
}

func TestFitItemKeepsAShortTitleBesideOneLongField(t *testing.T) {
	for name, long := range map[string]func(*IncidentListItem){
		"object name": func(it *IncidentListItem) {
			it.Workload = "csi-" + strings.Repeat("5f0c", 16) +
				strings.Repeat("-volume-attachment", 10)
		},
		"log line": func(it *IncidentListItem) {
			it.LogLine = strings.Repeat("[14:38:09 INF] Use ", 30)
		},
		"title": func(it *IncidentListItem) {
			it.Title = strings.Repeat("a title of many words ", 20)
		},
	} {
		t.Run(name, func(t *testing.T) {
			item := fitRow()
			long(&item)
			require.Greater(t, itemBytes(item), maxListItemBytes)

			got := fitItem(item)

			assert.LessOrEqual(t, itemBytes(got), maxListItemBytes)
			want := fitRow()
			if name != "title" {
				assert.Equal(t, want.Title, got.Title)
			}
			assert.Equal(t, want.Line, got.Line, "the row's why")
		})
	}
}

// What the row does not show goes first: a long cause is cut and
// every text the row shows stays whole.
func TestFitItemCutsWhatTheRowDoesNotShowFirst(t *testing.T) {
	item := fitRow()
	item.RootCause = strings.Repeat("cause ", 60)
	item.LogLine = strings.Repeat("log ", 30)
	require.Greater(t, itemBytes(item), maxListItemBytes)

	got := fitItem(item)

	assert.LessOrEqual(t, itemBytes(got), maxListItemBytes)
	assert.Less(t, len(got.RootCause), len(item.RootCause))
	assert.Equal(t, item.LogLine, got.LogLine)
	assert.Equal(t, item.Title, got.Title)
	assert.Equal(t, item.Workload, got.Workload)
}

// Two long texts the row shows are cut to one length, no more than
// the item needs, and the short ones stay whole.
func TestFitItemCutsTheLongestToOneLength(t *testing.T) {
	item := fitRow()
	item.RootCause = ""
	item.Title = strings.Repeat("t", 200)
	item.LogLine = strings.Repeat("l", 140)

	got := fitItem(item)

	assert.LessOrEqual(t, itemBytes(got), maxListItemBytes)
	assert.Equal(t, len([]rune(got.Title)), len([]rune(got.LogLine)))
	assert.Greater(t, itemBytes(got), maxListItemBytes-4)
	assert.Equal(t, item.Line, got.Line)
	assert.Equal(t, item.Workload, got.Workload)
}

func TestFitItemLeavesAnItemThatFits(t *testing.T) {
	item := fitRow()

	assert.Equal(t, item, fitItem(item))
}

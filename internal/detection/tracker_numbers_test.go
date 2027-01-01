package detection

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A crash loop's numbers grow on every restart while its wording stays:
// each step is Restated with the latest numbers, never Changed or
// Refreshed, and a step that moves nothing says nothing.
func TestTrackerRestatesGrowingNumbers(t *testing.T) {
	tr := NewTracker()
	id := inventory.EntityID{Kind: "container", Namespace: "shop",
		Name: "api-1/app"}
	crash := func(restarts, span string) []Finding {
		return []Finding{{Reason: "CrashLoopBackOff", Severity: Warning,
			Summary: "Container keeps crashing and is restarting with " +
				"back-off",
			Evidence: []Evidence{{Label: "restarts", Value: restarts},
				{Label: EvidenceRestartSpan, Value: span}}}}
	}
	tr.Observe(id, crash("6", "1h"))

	got := tr.Observe(id, crash("40", "6h"))
	require.Len(t, got, 1)
	assert.Equal(t, Restated, got[0].Kind)
	assert.Equal(t, "40", evidenceValue(got[0].Finding, "restarts"))
	assert.Equal(t, "6h",
		evidenceValue(got[0].Finding, EvidenceRestartSpan))

	assert.Empty(t, tr.Observe(id, crash("40", "6h")),
		"nothing moved, nothing to restate")
}

// A new error line with the same normalised form is not a number of the
// finding's own: it is left to keepProof and changed, not restated.
func TestTrackerDoesNotRestateTheErrorLine(t *testing.T) {
	tr := NewTracker()
	id := inventory.EntityID{Kind: "container", Namespace: "shop",
		Name: "api-1/app"}
	crash := func(line string) []Finding {
		return []Finding{{Reason: "CrashLoopBackOff", Severity: Warning,
			Summary:  "Container keeps crashing",
			Evidence: []Evidence{{Label: EvidenceError, Value: line}}}}
	}
	tr.Observe(id, crash("request 4411 failed"))

	assert.Empty(t, tr.Observe(id, crash("request 4412 failed")))
}

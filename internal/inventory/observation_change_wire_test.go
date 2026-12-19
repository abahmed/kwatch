package inventory

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A recorded change keeps the commit and the revision deployed before
// it through the observation codec, and a record without the previous
// revision decodes as before.
func TestObservationChangeKeepsThePreviousRevision(t *testing.T) {
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		change Change
	}{
		{"with a previous revision", Change{At: at, App: "argocd/shop",
			Commit: "952c55b", Previous: "d4e5f6a"}},
		{"without one", Change{At: at, App: "argocd/shop",
			Commit: "952c55b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(Observation{Kind: Changed,
				Change: tt.change})
			require.NoError(t, err)
			var back Observation
			require.NoError(t, json.Unmarshal(data, &back))
			assert.Equal(t, tt.change.Previous, back.Change.Previous)
			assert.Equal(t, tt.change.Commit, back.Change.Commit)
		})
	}
}

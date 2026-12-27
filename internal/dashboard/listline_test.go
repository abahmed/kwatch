package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
)

// An active row's line is the why when there is one, else the issue
// page's "What's wrong?"; a resolved row has none.
func TestRowLineSaysWhatIsWrong(t *testing.T) {
	known := whyIncident("w1")
	bare := known
	bare.ID, bare.Cause = "w2", nil
	bare.Members = map[detection.Key]detection.Finding{
		{Entity: bare.Root, Reason: "a"}: {Entity: bare.Root,
			Summary: "2 of 3 Service backends are ready"}}
	done := known
	done.ID, done.State = "w3", incident.Resolved
	s := newTestServer(known, bare, done)
	v := s.view()

	line := func(id, why string) string {
		return s.lineFor(v, id, why, "rev").text
	}
	assert.Equal(t, "The why.", line("w1", "The why."))
	assert.NotEmpty(t, line("w2", ""))
	assert.Empty(t, line("w3", "The why."))
}

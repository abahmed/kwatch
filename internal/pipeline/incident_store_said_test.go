package pipeline

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

func saidRecord(id string, state incident.State, at int) incident.Record {
	return incident.Record{ID: id, State: state, Said: incident.Account{
		At: time.Unix(int64(at), 0),
		Lines: []incident.SaidLine{
			{Text: strings.Repeat("x", 100)}}}}
}

// Over the limit the accounts go, resolved and older first; every
// incident is still saved and the caller's records are untouched.
func TestBoundSaidDropsAccountsNeverIncidents(t *testing.T) {
	in := []incident.Record{
		saidRecord("resolved", incident.Resolved, 9),
		saidRecord("old", incident.Open, 1),
		saidRecord("new", incident.Open, 2),
	}

	got := boundSaid(in, 200)

	assert.Len(t, got, 3)
	assert.Empty(t, got[0].Said.Lines)
	assert.NotEmpty(t, got[1].Said.Lines)
	assert.NotEmpty(t, got[2].Said.Lines)
	assert.NotEmpty(t, in[0].Said.Lines)

	got = boundSaid(in, 100)
	assert.Empty(t, got[1].Said.Lines)
	assert.NotEmpty(t, got[2].Said.Lines)

	for _, r := range boundSaid(in, 0) {
		assert.Empty(t, r.Said.Lines)
		assert.NotEmpty(t, r.ID)
	}
}

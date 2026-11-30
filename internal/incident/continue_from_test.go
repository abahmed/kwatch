package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
)

// A failure kwatch saw begin in the run whose clocks it restored is
// not one found at this process's start: its incident takes the short
// page settle, as without the restart.
func TestFoundAtStartCountsFromTheRestoredRun(t *testing.T) {
	m := NewManager(Config{}, nil)
	m.noteStart(at(time.Hour))
	f := podSig("service-a")
	f.Since = at(30 * time.Minute)
	p := &Incident{Opened: at(time.Hour + 5*time.Second),
		Members: map[detection.Key]detection.Finding{f.Key(): f}}
	assert.True(t, m.foundAtStart(p), "older than this process")

	m.ContinueFrom(at(0))
	assert.False(t, m.foundAtStart(p), "seen begin by the earlier run")
	assert.True(t, m.started.Equal(at(time.Hour)),
		"the process start still bounds its own pods' wait")
}

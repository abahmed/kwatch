package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// A cause never told that differs from the one told last is news once it
// has held for CauseHold: the incident needs a timer for that moment, or
// the news waits for whichever wake comes by next.
func TestCauseMemoryHoldDueIsWhenTheCandidateHasHeld(t *testing.T) {
	t0 := time.Unix(1_700_000_000, 0)
	var c causeMemory
	_, ok := c.holdDue()
	assert.False(t, ok, "nothing is held before a cause was told")

	c.record("release")
	c.note("startup", t0)
	due, ok := c.holdDue()
	assert.True(t, ok)
	assert.Equal(t, t0.Add(CauseHold), due)

	c.note("startup", due)
	_, ok = c.holdDue()
	assert.False(t, ok, "held: it is news now, nothing to wait for")
}

// The cause told last, or one told before, is never news by itself.
func TestCauseMemoryHoldDueIgnoresTheCauseToldAlready(t *testing.T) {
	t0 := time.Unix(1_700_000_000, 0)
	var c causeMemory
	c.record("release")
	c.record("startup")
	c.note("startup", t0)
	_, ok := c.holdDue()
	assert.False(t, ok, "the cause told last")
	c.note("release", t0)
	_, ok = c.holdDue()
	assert.False(t, ok, "a cause told before")
	c.note("other", t0)
	_, ok = c.holdDue()
	assert.True(t, ok)
}

// One change found guilty by another rule is not told again.
func TestOneChangeIsOneCause(t *testing.T) {
	told := "liveness-kills;deployment/shop/api;;livenessProbe"
	assert.True(t, blamesSameChange(told,
		"probe-wrong-protocol;deployment/shop/api;;livenessProbe"))
	assert.False(t, blamesSameChange(told,
		"own-change;deployment/shop/api;;image"))
	assert.False(t, blamesSameChange("a;deployment/shop/api;;",
		"b;deployment/shop/api;;"))
	assert.False(t, blamesSameChange("", ""))
}

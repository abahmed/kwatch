package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// staleOnReturn runs returns of a told notification every 16 minutes
// for two days, and makes its told fingerprint stale (news waiting to
// be told) right before return n after the daily line fell due: n = 0
// is the return the line is decided on, n = 1 the one after it. It
// returns every decision made.
func staleOnReturn(t *testing.T, n int) []Decision {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.observe(serviceA.Entity)
	failOnce(r, serviceA, 0, 20*time.Minute)
	back := r.only().Resolved.Add(37 * time.Minute)
	id := r.only().ID
	var out []Decision
	seen := -1
	for now := back; now.Before(back.Add(48 * time.Hour)); {
		r.m.mu.Lock()
		p := r.m.incidents[id]
		since := p.marks.ReturnsSince
		if !since.IsZero() && now.Sub(since) >= ChronicRemindEvery {
			seen++
		}
		if seen == n {
			// What the thread was last told differs from now.
			p.Digest, p.causes.said.digest = "stale", "stale"
		}
		r.m.mu.Unlock()
		r.raise(now, serviceA)
		for stop := now.Add(6 * time.Minute); now.Before(stop); {
			out = append(out, r.tick(now)...)
			now = now.Add(30 * time.Second)
		}
		r.clear(now, serviceA)
		for stop := now.Add(10 * time.Minute); now.Before(stop); {
			out = append(out, r.tick(now)...)
			now = now.Add(30 * time.Second)
		}
	}
	return out
}

// News waiting on the return the daily line is decided on is still
// told: the line is a count for the digest, not a message that tells
// the incident as it is now.
func TestHeldReturnLineKeepsPendingNews(t *testing.T) {
	control := staleOnReturn(t, 1)
	require.NotEmpty(t, stillReturning(control))
	assert.GreaterOrEqual(t,
		indexOfReason(control, ReasonMaterialChange), 0,
		"news on a later return is told")

	ds := staleOnReturn(t, 0)
	require.NotEmpty(t, stillReturning(ds))
	assert.GreaterOrEqual(t, indexOfReason(ds, ReasonMaterialChange), 0,
		"news on the due return is told too")
}

package dashboard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

func TestDetailSaysWhenTheFixWasConfirmed(t *testing.T) {
	confirmed := testEpoch.Add(20 * time.Minute)
	p := testIncident("a", "shop", -time.Hour)
	assert.Nil(t, detailOf(t, newTestServer(p), "a").Recovery,
		"not confirmed yet")

	p.Recovery = incident.Recovery{Watching: true, ConfirmedAt: confirmed}
	d := detailOf(t, newTestServer(p), "a")

	assert.Equal(t, &RecoveryInfo{ConfirmedAt: confirmed,
		ConfirmMinutes: 30}, d.Recovery)
}

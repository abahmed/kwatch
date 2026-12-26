package slack

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/delivery/providertest"
)

func TestSlackWithThreadsKeepsUpdatesInTheThread(t *testing.T) {
	s, recorder := threadedSlack(t)
	ctx := context.Background()

	require.NoError(t, s.SendIncident(ctx, providertest.Announce()))
	require.NoError(t, s.SendIncident(ctx, providertest.Update()))

	require.Equal(t, "root-ts", recorder.posts[1].threadTS)
}

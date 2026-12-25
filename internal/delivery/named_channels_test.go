package delivery

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/delivery/transport"
)

// TestTwoChannelsOfOneProvider: both channels are built by the Slack
// factory with their own settings, told apart by name, and each keeps
// its own threads.
func TestTwoChannelsOfOneProvider(t *testing.T) {
	runtime := config.RuntimeConfigFor(&config.Config{
		Alert: map[string]map[string]interface{}{
			"slack":            {"channel": "ours"},
			"slack/customer-a": {"channel": "theirs"},
		},
	})
	built := map[string]*threadedProvider{}
	manager := NewManagerWithDependencies(
		Dependencies{Clock: clock.RealClock{}})
	require.NoError(t, manager.InitRuntime(runtime, func(
		provider string, settings map[string]interface{},
		_ transport.ProviderContext,
	) Provider {
		require.Equal(t, "slack", provider)
		channel, _ := settings["channel"].(string)
		built[channel] = &threadedProvider{
			threads: map[string]string{"incident": channel}}
		return built[channel]
	}))

	assert.Equal(t, []string{"slack", "slack/customer-a"},
		manager.ProviderNames())
	results := manager.SendTestAlert(context.Background(),
		"slack/customer-a", "hello", time.Second)
	require.Len(t, results, 1)
	assert.Equal(t, built["theirs"].Name()+"/customer-a",
		results[0].Provider)

	saved := manager.SnapshotThreads()
	require.Len(t, saved, 2)
	built["ours"].threads, built["theirs"].threads = nil, nil
	manager.RestoreThreads(saved)
	assert.Equal(t, "ours", built["ours"].threads["incident"])
	assert.Equal(t, "theirs", built["theirs"].threads["incident"])
}

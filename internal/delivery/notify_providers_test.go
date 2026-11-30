package delivery

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/notification"
)

func pendingTargets(m *Manager) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for _, job := range m.pending {
		out = append(out, job.target)
	}
	return out
}

func twoProviderManager() *Manager {
	quiet := func(int, notification.Message) error { return nil }
	return managerWithEntries([]providerEntry{
		{catalogName: "slack", provider: newMessageProvider(quiet)},
		{catalogName: "email", provider: newMessageProvider(quiet)},
	})
}

func TestNotifyProvidersQueuesOnlyForTheNamedProviders(t *testing.T) {
	m := twoProviderManager()

	m.NotifyProviders("update", []string{"email", "email"})

	require.Equal(t, []string{"email"}, pendingTargets(m))
}

func TestNotifyProvidersWithoutNamesGoesToEveryProvider(t *testing.T) {
	m := twoProviderManager()

	m.NotifyProviders("update", nil)

	require.ElementsMatch(t, []string{"slack", "email"}, pendingTargets(m))
}

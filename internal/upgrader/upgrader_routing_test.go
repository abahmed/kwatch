package upgrader

import (
	"context"
	"testing"

	"github.com/google/go-github/v55/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/delivery"
)

type routedNotices struct {
	collectedNotices
	routed    []string
	providers [][]string
}

func (r *routedNotices) NotifyProviders(msg string, names []string) {
	r.routed = append(r.routed, msg)
	r.providers = append(r.providers, names)
}

func announceWith(
	t *testing.T, cfg *config.Upgrader, notifier Notifier,
) {
	t.Helper()
	tag := "v99.0.0"
	mockGithub := new(MockGitHubClient)
	mockGithub.On("GetLatestRelease", mock.Anything, "abahmed", "kwatch").
		Return(&github.RepositoryRelease{TagName: &tag}, nil, nil)
	u := newTestUpgrader(cfg, &delivery.Manager{}, &memoryVersions{})
	u.deliveryManager = notifier
	u.githubClient = mockGithub
	u.current = "v1.0.0"
	u.checkRelease(context.Background())
}

func TestNoticeGoesOnlyToNotifyProviders(t *testing.T) {
	n := &routedNotices{}

	announceWith(t, &config.Upgrader{NotifyProviders: []string{"email"}}, n)

	assert.Equal(t, [][]string{{"email"}}, n.providers)
	assert.Empty(t, n.messages, "no provider outside the list is told")
}

func TestNoticeGoesToEveryProviderWhenNoneAreNamed(t *testing.T) {
	n := &routedNotices{}

	announceWith(t, &config.Upgrader{}, n)

	assert.Len(t, n.messages, 1)
	assert.Empty(t, n.routed)
}

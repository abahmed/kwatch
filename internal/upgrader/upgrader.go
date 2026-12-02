package upgrader

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/go-github/v55/github"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/version"
)

// updateMessage announces a newer release to every provider: one plain
// sentence with the low marker and no links, like every notice.
const updateMessage = "🟡 kwatch %s is available; this cluster runs %s."

type GitHubReleaseChecker interface {
	GetLatestRelease(
		ctx context.Context,
		owner, repo string,
	) (*github.RepositoryRelease, *github.Response, error)
}

type GitHubClient struct {
	client *http.Client
}

func (c *GitHubClient) GetLatestRelease(
	ctx context.Context,
	owner, repo string,
) (*github.RepositoryRelease, *github.Response, error) {
	if c.client == nil {
		return nil, nil, fmt.Errorf("github HTTP client is not configured")
	}
	client := github.NewClient(c.client)
	return client.Repositories.GetLatestRelease(ctx, owner, repo)
}

type Notifier interface {
	Notify(msg string)
}

// ProviderNotifier sends a message to named providers only.
type ProviderNotifier interface {
	NotifyProviders(msg string, providers []string)
}

type VersionTracker interface {
	GetNotifiedVersion(ctx context.Context) string
	SetNotifiedVersion(ctx context.Context, version string) error
}

type Upgrader struct {
	config             *config.Upgrader
	deliveryManager    Notifier
	persistenceManager VersionTracker
	githubClient       GitHubReleaseChecker
	// notified remembers the last announced version for the process
	// lifetime when there is no persistence manager.
	notified string
	// current is the running build's version; a build that is not a
	// release (dev, e2e) has no newer release to announce.
	current string
}

func NewUpgrader(
	upCfg *config.Upgrader,
	deliveryManager Notifier,
	persistenceManager VersionTracker,
	httpClient *http.Client,
) *Upgrader {
	copied := config.Upgrader{}
	if upCfg != nil {
		copied = *upCfg
	}
	upCfg = &copied
	skip, _, err := config.ParseEnvBool(
		"SKIP_UPGRADE_CHECK", os.Getenv("SKIP_UPGRADE_CHECK"))
	if err != nil {
		// The constructor cannot fail; the check stays on.
		klog.ErrorS(err, "ignoring SKIP_UPGRADE_CHECK",
			"component", "upgrader")
	}
	if skip {
		upCfg.DisableUpdateCheck = true
	}
	return &Upgrader{
		config:             upCfg,
		deliveryManager:    deliveryManager,
		persistenceManager: persistenceManager,
		githubClient:       &GitHubClient{client: httpClient},
		current:            version.Short(),
	}
}

func (u *Upgrader) CheckUpdates(ctx context.Context) error {
	if u.config.DisableUpdateCheck ||
		version.Short() == "dev" {
		if u.config.DisableUpdateCheck {
			klog.InfoS("update check disabled", "component", "upgrader")
		}
		return nil
	}

	if u.isPrerelease(version.Short()) {
		klog.InfoS(
			"prerelease build; skipping update check",
			"component",
			"upgrader",
			"version",
			version.Short(),
		)
		return nil
	}

	u.checkRelease(ctx)

	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			klog.InfoS("upgrader stopped")
			return nil
		case <-ticker.C:
			u.checkRelease(ctx)
		}
	}
}

// isPrerelease reports whether the baked version string denotes a prerelease
// (e.g. v0.11.0-rc.1). RC builds opt into the dev channel, so their users are
// never nagged with notices for the latest stable release.
func (u *Upgrader) isPrerelease(version string) bool {
	return strings.Contains(version, "-rc")
}

func (u *Upgrader) checkRelease(ctx context.Context) {
	r, _, err := u.githubClient.GetLatestRelease(
		ctx,
		"abahmed",
		"kwatch")
	if err != nil {
		klog.InfoS("failed to get latest release", "error", err.Error())
		return
	}

	if r.TagName == nil {
		klog.InfoS("failed to get release tag", "release", r)
		return
	}
	// The tag goes into a message to every provider, so only a strict
	// version is accepted: text of any other shape is never forwarded.
	if !validReleaseTag(*r.TagName) {
		klog.InfoS("ignoring a latest release whose tag is not a version",
			"component", "upgrader")
		return
	}

	if !isNewer(*r.TagName, u.current) {
		return
	}

	if u.notified == *r.TagName ||
		(u.persistenceManager != nil &&
			u.persistenceManager.GetNotifiedVersion(ctx) == *r.TagName) {
		klog.V(4).InfoS(
			"already notified about version, skipping",
			"version", *r.TagName)
		return
	}

	u.announce(updateNotice(*r.TagName, u.current))

	// Remember the notice in memory first: if the state cannot be
	// written, the next check must not announce the version again.
	u.notified = *r.TagName
	if u.persistenceManager != nil {
		if err := u.persistenceManager.SetNotifiedVersion(
			ctx,
			*r.TagName,
		); err != nil {
			klog.InfoS("failed to set notified version", "error", err)
		}
	}
}

// announce sends the notice to upgrader.notifyProviders, or to every
// provider when none are named.
func (u *Upgrader) announce(msg string) {
	if names := u.config.NotifyProviders; len(names) > 0 {
		if routed, ok := u.deliveryManager.(ProviderNotifier); ok {
			routed.NotifyProviders(msg, names)
			return
		}
	}
	u.deliveryManager.Notify(msg)
}

// updateNotice is the message announcing release latest to a cluster
// that runs current.
func updateNotice(latest, current string) string {
	return fmt.Sprintf(updateMessage, latest, current)
}

package app

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/alert/catalog"
	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/config/crd"
	"github.com/abahmed/kwatch/internal/dashboard"
	"github.com/abahmed/kwatch/internal/delivery"
	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/heartbeat"
	inventorykube "github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/rbac"
	"github.com/abahmed/kwatch/internal/redact"
)

// bootstrap is the infrastructure every replica builds before the Lease is
// acquired: clients, health, delivery. Nothing here writes state; that
// belongs to the active session.
type bootstrap struct {
	runtime         config.RuntimeConfig
	clients         kubeclient.ClientSet
	healthServer    *health.HealthServer
	dashboardServer *dashboard.Server
	deliveryManager *delivery.Manager
	securityMonitor *rbac.Monitor
	heartbeat       *heartbeat.HeartbeatMonitor
	clock           clock.Clock
	threadWake      *threadWake
	// license is the licensing wiring built from the configuration.
	license *licenseSetup
	// overlay is how the startup KwatchConfig turned out.
	overlay overlayOutcome
	// displayName is the cluster name messages and the dashboard show:
	// the configured one, or one detected at start. Alert keys never
	// use a detected name (clusterDisplayName).
	displayName string
}

func newBootstrap(
	ctx context.Context,
	cfg *config.Config,
	now func() time.Time, processStart time.Time,
	api *crd.StartupRetry,
) (*bootstrap, error) {
	clockSource := clock.Func(now)
	clients, err := kubeclient.NewClusterClientSet(&net.Resolver{}, clockSource)
	if err != nil {
		return nil, fmt.Errorf("create application clients: %w", err)
	}
	cfg, overlay, err := applyStartupCRD(
		ctx, cfg, clients.Dynamic, loadConfig, func() ([]byte, bool) {
			return readLastGood(StatePath(), clockSource.Now)
		}, api)
	if err != nil {
		return nil, fmt.Errorf("apply startup CRD configuration: %w", err)
	}
	// Report warnings once, after the overlay, so KwatchConfig typos are
	// reported next to the file's.
	logConfigWarnings(cfg)
	// The setting was validated with the configuration, so this cannot
	// fail for a configuration that loaded.
	if err := redact.Configure(cfg.RedactOptions()); err != nil {
		return nil, fmt.Errorf("configure redaction: %w", err)
	}
	// The overlay may change monitor and alert settings, so the snapshot
	// and the clients that depend on it (outbound HTTP, kubelet) are built
	// once, here.
	runtime, displayName, nameFrom := clusterRuntime(
		ctx, cfg, clients.Kubernetes)
	clients, err = clients.WithRuntime(runtime)
	if err != nil {
		return nil, fmt.Errorf("create configured clients: %w", err)
	}
	wake := &threadWake{}
	deliveryManager, err := newDeliveryManager(
		runtime, clients, clockSource, wake)
	if err != nil {
		return nil, err
	}
	healthServer := newHealthServer(runtime, clockSource, overlay.invalid)
	dashboardServer := newDashboardServer(
		ctx, runtime, clients.Kubernetes, clockSource)
	dashboardServer.SetClusterNameSource(nameFrom)
	boot := newBootstrapDeps(
		runtime, clients, healthServer, dashboardServer, deliveryManager,
		clockSource, wake, overlay, processStart,
	)
	boot.displayName = displayName
	return boot, nil
}

// clusterRuntime is the runtime snapshot of cfg and the cluster name
// shown to people, with where it came from. The snapshot keeps the
// configured name (or none): alert keys and tracker markers are built
// from it, so a name detected now, and not on a later start, never
// changes the key of an alert that is already open.
func clusterRuntime(
	ctx context.Context, cfg *config.Config, client kubernetes.Interface,
) (runtime config.RuntimeConfig, name, from string) {
	name, from = clusterDisplayName(ctx, cfg, client)
	return config.RuntimeConfigFor(cfg), name, from
}

// newBootstrapDeps assembles the bootstrap struct once the servers,
// delivery manager, and clients are built. Keeping it separate bounds
// newBootstrap's line count.
func newBootstrapDeps(
	runtime config.RuntimeConfig, clients kubeclient.ClientSet,
	healthServer *health.HealthServer, dashboardServer *dashboard.Server,
	deliveryManager *delivery.Manager, clockSource clock.Clock,
	threadWake *threadWake, overlay overlayOutcome, processStart time.Time,
) *bootstrap {
	return &bootstrap{
		runtime:         runtime,
		clients:         clients,
		healthServer:    healthServer,
		dashboardServer: dashboardServer,
		deliveryManager: deliveryManager,
		securityMonitor: rbac.NewMonitor(clients.Kubernetes,
			permissionChecks(runtime), clockSource,
			reportPermissions(healthServer)),
		// The heartbeat pings only while monitoring is ready.
		heartbeat: heartbeat.NewHeartbeatMonitorWithRuntime(
			runtime, clients.HTTP, healthServer.Ready),
		clock: clockSource, threadWake: threadWake,
		license: newLicenseSetup(runtime, processStart),
		overlay: overlay,
	}
}

// newDeliveryManager builds the delivery manager and its providers.
func newDeliveryManager(
	runtime config.RuntimeConfig, clients kubeclient.ClientSet,
	clockSource clock.Clock, wake *threadWake,
) (*delivery.Manager, error) {
	manager := delivery.NewManagerWithDependencies(
		delivery.Dependencies{
			HTTPClient: clients.HTTP, Clock: clockSource,
			OnDelivered: wake.Notify, Entitlements: feature.ProEntitlements(),
		},
	)
	if err := manager.InitRuntime(
		runtime, catalog.NewProvider,
	); err != nil {
		return nil, fmt.Errorf("initialize delivery providers: %w", err)
	}
	return manager, nil
}

// permissionChecks is every permission the audit verifies. With
// watch.secrets false kwatch is deliberately granted no Secret access, so
// the audit does not expect it, except the license instance Secret.
func permissionChecks(runtime config.RuntimeConfig) []inventorykube.Access {
	checks := rbac.Checks(kubeclient.GetNamespace(), electionLeaseName(),
		runtime.Lifecycle().CRDEnabled())
	if !runtime.Application().WatchSecrets {
		checks = inventorykube.WithoutResource(checks,
			inventorykube.SecretsResource)
	}
	if !runtime.Application().WatchConfigMaps {
		checks = inventorykube.WithoutResource(checks,
			inventorykube.ConfigMapsResource)
	}
	// The license instance Secret is a grant of its own, kept in every
	// mode, so it is checked whenever a key is configured, even with
	// watch.secrets false.
	if runtime.Lifecycle().License().Key != "" {
		checks = append(checks, rbac.LicenseChecks(
			kubeclient.GetNamespace(), licenseInstanceSecret)...)
	}
	return checks
}

// newHealthServer builds the health server.
func newHealthServer(
	runtime config.RuntimeConfig, now clock.Clock, overlayInvalid bool,
) *health.HealthServer {
	server := health.NewHealthServerWithClock(
		runtime.Lifecycle().HealthCheck(), now)
	reportOverlayHealth(server, overlayInvalid)
	return server
}

// newDashboardServer builds the optional dashboard server. It is off by
// default. The listener is opened later by the generation. The bearer token and the
// sign-in password come from KWATCH_DASHBOARD_TOKEN and
// KWATCH_DASHBOARD_PASSWORD (set by the chart from its Secret).
func newDashboardServer(
	ctx context.Context, runtime config.RuntimeConfig,
	client kubernetes.Interface, now clock.Clock,
) *dashboard.Server {
	dc := runtime.Lifecycle().Dashboard()
	if !dc.Enabled {
		return nil
	}
	auth, err := dashboardAuth(dc)
	if err != nil {
		klog.ErrorS(err, "dashboard is not served",
			"component", "dashboard-server")
		return nil
	}
	token, password := dashboardCredentials(
		ctx, client, envOrKwatch("POD_NAMESPACE"))
	if token == "" && password == "" && auth.OIDC == nil &&
		auth.GitHub == nil && auth.Proxy == nil {
		klog.InfoS("WARNING: dashboard is enabled but "+dashboardTokenEnv+
			" and "+dashboardPasswordEnv+" are empty; every dashboard "+
			"request is refused with 401", "component", "dashboard-server")
	}
	return dashboard.NewServer(dashboard.Options{
		Port:            dc.Port,
		Token:           token,
		Password:        password,
		TrustedProxies:  dc.TrustedProxies,
		TLSCertFile:     dc.TLSCertFile,
		TLSKeyFile:      dc.TLSKeyFile,
		SessionLifetime: dc.Lifetime(),
		SignInHelp:      dc.SignInHelp,
		Auth:            auth,
		Edition:         "pro",
		ChangeHistory:   true,
		MCP:             true,
		Scope:           dashboardScope(runtime.Scope(), now),
		Self: dashboard.Self{
			Namespace:  envOrKwatch("POD_NAMESPACE"),
			Deployment: envOrKwatch(dashboardDeploymentEnv),
		},
		// The active session compacts with the default policy.
		StateCapBytes: statePolicy(runtime.Lifecycle().State()).SizeCap,
		NodeName:      os.Getenv("NODE_NAME"),
	}, now)
}

// envOrKwatch is the environment value of name, or "kwatch" (the
// default namespace and release name) when it is empty.
func envOrKwatch(name string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return "kwatch"
}

// Dashboard environment: the bearer token, the sign-in password and the
// name of kwatch's own Deployment, all set by the chart.
const (
	dashboardPasswordEnv   = "KWATCH_DASHBOARD_PASSWORD"
	dashboardDeploymentEnv = "KWATCH_DEPLOYMENT_NAME"
)

// dashboardTokenEnv names the dashboard bearer token variable.
const dashboardTokenEnv = "KWATCH_DASHBOARD_TOKEN"

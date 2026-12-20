package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/feature"
)

func ssoConfig() *config.Config {
	c := &config.Config{Dashboard: oidcDashboard()}
	c.Runtime = config.CompileRuntimeConfig(c)
	return c
}

// Single sign-on configured without Pro keeps the dashboard off and says
// why, naming the fix.
func TestDashboardOffSaysWhySingleSignOnNeedsPro(t *testing.T) {
	out := captureKlog(t)
	c := ssoConfig()
	srv := newDashboardServer(context.Background(), c.Runtime, nil,
		clock.Func(time.Now),
		feature.CommunityEntitlements())
	klog.Flush()
	require.Nil(t, srv)
	require.Contains(t, out.String(), "dashboard off: single sign-on "+
		"needs Pro; renew the license or remove dashboard.auth")
}

// /status and the startup warning list it among the Pro settings that
// are not run.
func TestInactiveProNamesDashboardSingleSignOn(t *testing.T) {
	names := inactivePro(feature.CommunityEntitlements(), ssoConfig())
	require.Contains(t, names, string(feature.DashboardSSO))
	require.NotContains(t, inactivePro(feature.ProEntitlements(),
		ssoConfig()), string(feature.DashboardSSO))
}

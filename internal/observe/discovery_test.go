package observe

import (
	"context"
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDetectFindsServicesBySelectorLabels(t *testing.T) {
	srv := answer(200, `{"status":"success"}`)
	defer srv.Close()
	d := detector(Config{}, []Service{{Namespace: "obs", Name: "kps",
		Ports:    []int{9090},
		Selector: "app.kubernetes.io/name=prometheus,x=y"}},
		route{"kps.obs.svc:9090": srv})

	d.Refresh(context.Background())

	require.NotNil(t, d.Metrics())
	assert.Equal(t, "http://kps.obs.svc:9090", d.Metrics().Endpoint().URL)
}

func TestDetectIgnoresLookalikeSelectors(t *testing.T) {
	d := detector(Config{}, []Service{{Namespace: "obs", Name: "push",
		Ports:    []int{9090},
		Selector: "app.kubernetes.io/name=prometheus-pushgateway"}}, route{})

	d.Refresh(context.Background())

	assert.Empty(t, d.Tools())
}

func TestDetectRejectsAPageThatIsNoQueryAPI(t *testing.T) {
	srv := answer(200, `<html></html>`)
	defer srv.Close()
	d := detector(Config{}, []Service{{Namespace: "m",
		Name: "prometheus-operated", Ports: []int{9090}}},
		route{"prometheus-operated.m.svc:9090": srv})

	d.Refresh(context.Background())

	assert.Nil(t, d.Metrics())
	assert.Equal(t, []Tool{{ToolMetrics, StateNotReadable}}, d.Tools())
}

func TestGuardedClientRefusesAddresses(t *testing.T) {
	srv := answer(200, `{}`)
	defer srv.Close()
	refuse := func(ip net.IP) bool { return ip.IsLoopback() }

	_, err := guardedClient(refuse).Get(srv.URL)

	assert.ErrorIs(t, err, errRefusedAddress)
}

func TestAddressGuardSparesConfiguredBackends(t *testing.T) {
	d := NewDetector(Config{}, nil, nil).
		WithAddressGuard(func(net.IP) bool { return true })

	configured := d.client(Found{})
	found := d.client(Found{discovered: true})

	_, guarded := found.http.Transport.(*http.Transport)
	assert.True(t, guarded)
	assert.Nil(t, configured.http.Transport)
}

package kube

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

type proxyPage struct {
	status int
	body   string
	err    error
}

func (p *proxyPage) RoundTrip(r *http.Request) (*http.Response, error) {
	if p.err != nil {
		return nil, p.err
	}
	return &http.Response{StatusCode: p.status, Request: r,
		Body: io.NopCloser(strings.NewReader(p.body))}, nil
}

func proxyStateOf(poller *StatsPoller) string {
	node := inventory.CoreID(KindNode, "", "n1")
	for _, o := range poller.proxyObservations(
		context.Background(), node, time.Now()) {
		return o.Attributes[AttrProxyState].AsText()
	}
	return ""
}

func TestProxyStateFollowsTheHealthPage(t *testing.T) {
	const updated = `{"lastUpdated":"2026-09-29T10:00:00Z"`
	page := &proxyPage{err: syscall.ECONNREFUSED}
	poller := NewStatsPoller(StatsConfig{
		ProxyHTTP: &http.Client{Transport: page},
		NodeIP:    func(inventory.EntityID) string { return "10.0.0.1" },
	})
	assert.Empty(t, proxyStateOf(poller), "never answered: no kube-proxy")

	*page = proxyPage{status: 200, body: "<html>hello</html>"}
	assert.Empty(t, proxyStateOf(poller), "another program on the port")

	*page = proxyPage{status: 200, body: updated + "}"}
	assert.Equal(t, ProxyServes, proxyStateOf(poller))

	*page = proxyPage{err: errors.New("i/o timeout")}
	assert.Empty(t, proxyStateOf(poller), "the way may be closed")

	*page = proxyPage{status: 503, body: updated + "}"}
	assert.Equal(t, ProxyStale, proxyStateOf(poller))

	*page = proxyPage{status: 503, body: updated + `,"nodeEligible":false}`}
	assert.Equal(t, ProxyServes, proxyStateOf(poller), "node is leaving")

	*page = proxyPage{err: syscall.ECONNREFUSED}
	assert.Equal(t, ProxyStopped, proxyStateOf(poller))
}

func TestProxyIsNotReadWithoutAnAddress(t *testing.T) {
	assert.Empty(t, proxyStateOf(NewStatsPoller(StatsConfig{})))
	assert.Empty(t, proxyStateOf(NewStatsPoller(StatsConfig{
		ProxyHTTP: &http.Client{},
		NodeIP:    func(inventory.EntityID) string { return "" },
	})))
}

package kube

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// kube-proxy writes the rules that carry a Service's address to its pods
// on every node. When it stops, the rules already there keep working and
// every later change is lost: calls from that node go to pods that are
// gone. Kubernetes shows none of it where kube-proxy is a service of the
// machine. Its health page is open to the cluster by default, and is read
// with the node's statistics.
const (
	// AttrProxyState is what the health page of the node's kube-proxy
	// says: ProxyServes, ProxyStale or ProxyStopped. Absent on a node
	// where the page never answered, such as one with another proxy.
	AttrProxyState = "proxy.state"
	// AttrProxyUpdated is when kube-proxy last wrote its rules, by its
	// own account.
	AttrProxyUpdated = "proxy.updated"

	// ProxyServes is a kube-proxy that says it is healthy.
	ProxyServes = "serves"
	// ProxyStale is one that says it could not write its rules.
	ProxyStale = "stale"
	// ProxyStopped is one that answered before and whose port now
	// refuses connections while the node's kubelet answers.
	ProxyStopped = "stopped"

	proxySource       = "kube-proxy"
	proxyHealthPort   = 10256
	proxyReadTimeout  = 3 * time.Second
	maxProxyPageBytes = 16 << 10
)

// proxyWatch remembers the nodes whose kube-proxy answered, each with
// the UID of the machine that answered: a new machine that joins under
// the name of one that left has not answered yet.
type proxyWatch struct {
	mu       sync.Mutex
	answered map[inventory.EntityID]string
}

func newProxyWatch() *proxyWatch {
	return &proxyWatch{answered: map[inventory.EntityID]string{}}
}

// note records what a read of the machine uid under node says and
// returns the state to tell; "" says nothing about the node.
func (w *proxyWatch) note(node inventory.EntityID, uid, state string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if state == ProxyServes || state == ProxyStale {
		w.answered[node] = uid
	}
	if seen, ok := w.answered[node]; !ok || seen != uid {
		return ""
	}
	return state
}

// forget drops the nodes not in present, by name: a node that left the
// cluster is not read again.
func (w *proxyWatch) forget(present map[string]bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for node := range w.answered {
		if !present[node.Name] {
			delete(w.answered, node)
		}
	}
}

// proxyHealth is the part of the health page that is read. An older
// kube-proxy leaves NodeEligible out.
type proxyHealth struct {
	LastUpdated  time.Time `json:"lastUpdated"`
	NodeEligible *bool     `json:"nodeEligible"`
}

// proxyObservations read the health page of the node's kube-proxy. A
// read that fails in any way but a refused connection says nothing: the
// way to the port may be closed to kwatch.
func (p *StatsPoller) proxyObservations(
	ctx context.Context, node inventory.EntityID, now time.Time,
) []inventory.Observation {
	if p.cfg.ProxyHTTP == nil || p.cfg.NodeIP == nil {
		return nil
	}
	ip := p.cfg.NodeIP(node)
	if ip == "" {
		return nil
	}
	uid := ""
	if p.cfg.NodeUID != nil {
		uid = p.cfg.NodeUID(node)
	}
	state, updated := p.readProxy(ctx, ip)
	if state = p.proxies.note(node, uid, state); state == "" {
		return nil
	}
	o := ProxyStateObservation(node, state, now)
	if state == ProxyStale && !updated.IsZero() {
		o.Attributes[AttrProxyUpdated] = inventory.Time(updated)
	}
	return []inventory.Observation{o}
}

// ProxyStateObservation is what is known of the node's kube-proxy.
func ProxyStateObservation(
	node inventory.EntityID, state string, at time.Time,
) inventory.Observation {
	return inventory.Observation{Kind: inventory.Observed,
		Source: proxySource, At: at, Entity: node,
		Attributes: map[string]inventory.Value{
			AttrProxyState: inventory.Text(state)}}
}

// readProxy is the state one read shows, "" when it shows none.
func (p *StatsPoller) readProxy(
	ctx context.Context, ip string,
) (string, time.Time) {
	ctx, cancel := context.WithTimeout(ctx, proxyReadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+
		net.JoinHostPort(ip, strconv.Itoa(proxyHealthPort))+"/healthz", nil)
	if err != nil {
		return "", time.Time{}
	}
	resp, err := p.cfg.ProxyHTTP.Do(req)
	if errors.Is(err, syscall.ECONNREFUSED) {
		return ProxyStopped, time.Time{}
	}
	if err != nil {
		return "", time.Time{}
	}
	defer func() { _ = resp.Body.Close() }()
	var page proxyHealth
	if json.NewDecoder(io.LimitReader(resp.Body, maxProxyPageBytes)).
		Decode(&page) != nil || page.LastUpdated.IsZero() {
		return "", time.Time{}
	}
	switch {
	case resp.StatusCode == http.StatusOK:
		return ProxyServes, page.LastUpdated
	case resp.StatusCode == http.StatusServiceUnavailable &&
		(page.NodeEligible == nil || *page.NodeEligible):
		return ProxyStale, page.LastUpdated
	}
	// A node on its way out answers 503 as well: that is no failure.
	return ProxyServes, page.LastUpdated
}

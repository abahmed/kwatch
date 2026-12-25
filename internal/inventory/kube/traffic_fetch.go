package kube

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// AttrScrape is a pod's Prometheus scrape annotations, "scheme port
// path", set only when prometheus.io/scrape is "true".
const AttrScrape = "scrape"

const (
	maxTrafficPageBytes = 4 << 20
	trafficTimeout      = 3 * time.Second
)

// scrapeText reads the scrape annotations of a pod; "" when it asks for
// none.
func scrapeText(annotations map[string]string) string {
	if annotations["prometheus.io/scrape"] != "true" {
		return ""
	}
	scheme := "http"
	if annotations["prometheus.io/scheme"] == "https" {
		scheme = "https"
	}
	path := annotations["prometheus.io/path"]
	if !strings.HasPrefix(path, "/") {
		path = "/metrics"
	}
	port := annotations["prometheus.io/port"]
	if strings.ContainsAny(port+path, " \t\n") {
		return ""
	}
	return scheme + " " + port + " " + path
}

// PageReader reads metrics pages from pods: bounded in size and time,
// without redirects or a proxy, and never from a sensitive address.
type PageReader struct{ client *http.Client }

// NewPageReader restricts client; with none, or one whose transport
// cannot be restricted, nothing is read.
func NewPageReader(client *http.Client) *PageReader {
	restricted := newRestrictedAccess(nil, nil, client).client
	if restricted != nil {
		restricted.CheckRedirect = func(
			*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return &PageReader{client: restricted}
}

// Read returns the page at scheme://ip:port/path.
func (r *PageReader) Read(
	ctx context.Context, scheme, ip, port, path string,
) ([]byte, bool) {
	if r == nil || r.client == nil || ip == "" || port == "" {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, trafficTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		scheme+"://"+net.JoinHostPort(ip, port)+path, nil)
	if err != nil {
		return nil, false
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	body, err := io.ReadAll(
		io.LimitReader(resp.Body, maxTrafficPageBytes))
	return body, err == nil
}

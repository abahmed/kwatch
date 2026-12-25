package kube

import (
	"context"
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A pod's owner writes its scrape annotations, so they may choose a port
// and a path of that pod and never another host.
func TestScrapeAnnotationsCannotNameAnotherHost(t *testing.T) {
	for _, port := range []string{
		"80@example.com", "80@example.com:8080", "80/x", "80?x", "80#x",
		"0", "-1", "65536", "http",
	} {
		assert.Empty(t, scrapeText(map[string]string{
			"prometheus.io/scrape": "true", "prometheus.io/port": port,
		}), port)
	}
	assert.Equal(t, "http 8080 /metrics", scrapeText(map[string]string{
		"prometheus.io/scrape": "true", "prometheus.io/port": "8080",
	}))
}

func TestPageReaderDialsOnlyThePod(t *testing.T) {
	dialled := ""
	client := &http.Client{Transport: &http.Transport{}}
	reader := NewPageReader(client)
	transport := reader.client.Transport.(*http.Transport)
	transport.DialContext = func(
		_ context.Context, _, address string,
	) (net.Conn, error) {
		dialled = address
		return nil, net.ErrClosed
	}
	_, ok := reader.Read(context.Background(), "http", "10.0.0.7",
		"80@example.com", "/metrics")
	assert.False(t, ok)
	assert.Empty(t, dialled)

	_, _ = reader.Read(context.Background(), "http", "10.0.0.7", "80",
		"/metrics")
	assert.Equal(t, "10.0.0.7:80", dialled)
}

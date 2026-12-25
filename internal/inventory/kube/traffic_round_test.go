package kube

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

type fakePages struct{ failed int }

func (f *fakePages) Read(
	context.Context, string, string, string, string,
) ([]byte, bool) {
	return []byte(`traefik_service_requests_total{code="503",` +
		`service="shop-orders-80@kubernetes"} ` +
		strconv.Itoa(f.failed)), true
}

func TestTrafficRoundRecordsFailuresOnTheService(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	put := func(id inventory.EntityID, attrs map[string]inventory.Value) {
		model.Apply(inventory.Observation{Kind: inventory.Observed,
			At: trafficStart, Entity: id, Attributes: attrs})
	}
	service := inventory.CoreID(KindService, "shop", "orders")
	put(service, map[string]inventory.Value{
		AttrPorts: inventory.Text("80/TCP->8080")})
	put(inventory.CoreID(KindPod, "edge", "traefik-1"),
		map[string]inventory.Value{AttrPodIP: inventory.Text("10.0.0.9")})
	put(inventory.CoreID(KindContainer, "edge", "traefik-1/t"),
		map[string]inventory.Value{
			AttrImage: inventory.Text("docker.io/traefik:v3.1")})
	pages := &fakePages{}
	now := trafficStart
	var sent []inventory.Observation
	round := NewTrafficRound(TrafficRoundConfig{Model: model,
		Pages: pages, Now: func() time.Time { return now },
		Submit: func(_ context.Context, o ...inventory.Observation) {
			sent = append(sent, o...)
		}})
	for _, failed := range []int{0, 0, 5} {
		pages.failed = failed
		round.Round(context.Background())
		now = now.Add(time.Minute)
	}
	require.Len(t, sent, 1)
	assert.Equal(t, service, sent[0].Entity)
	errs, _ := sent[0].Attributes[AttrGatewayErrors].AsNumber()
	assert.EqualValues(t, 5, errs)
}

func TestBackendNamesNeverGuess(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	for _, name := range []string{"api", "api-internal"} {
		model.Apply(inventory.Observation{Kind: inventory.Observed,
			At:     trafficStart,
			Entity: inventory.CoreID(KindService, "shop", name),
			Attributes: map[string]inventory.Value{
				AttrPorts: inventory.Text("80/TCP->80")}})
	}
	names := newBackendNames(model)
	id, ok := names.service("shop-api-internal-80@kubernetes")
	require.True(t, ok)
	assert.Equal(t, "api-internal", id.Name)
	_, ok = names.service("shop-api-internal-http@kubernetes")
	assert.False(t, ok, "two Services could be meant")
	_, ok = names.service("shop-gone-80@kubernetes")
	assert.False(t, ok)
}

func TestScrapeTextAndAppTraffic(t *testing.T) {
	assert.Empty(t, scrapeText(nil))
	text := scrapeText(map[string]string{"prometheus.io/scrape": "true",
		"prometheus.io/port": "9000"})
	scheme, port, path, ok := ScrapeTarget(text)
	require.True(t, ok)
	assert.Equal(t, []string{"http", "9000", "/metrics"},
		[]string{scheme, port, path})
	got, ok := ReadAppTraffic([]byte(
		"http_requests_total{status=\"500\"} 3\n" +
			"http_requests_total{status=\"200\"} 7\n"))
	require.True(t, ok)
	assert.Equal(t, AppTraffic{Requests: 10, Errors: 3}, got)
	_, ok = ReadAppTraffic([]byte("up 1\n"))
	assert.False(t, ok)
}

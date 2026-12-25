package investigate

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestTrafficChecksReadTheIncidentsPods(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	dep := inventory.CoreID(kube.KindDeployment, "shop", "api")
	pod := inventory.CoreID(kube.KindPod, "shop", "api-1")
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	model.Apply(inventory.Observation{Kind: inventory.Observed, At: at,
		Entity: dep})
	model.Apply(inventory.Observation{Kind: inventory.Observed, At: at,
		Entity: pod, Attributes: map[string]inventory.Value{
			kube.AttrPhase:  inventory.Text("Running"),
			kube.AttrPodIP:  inventory.Text("10.0.0.1"),
			kube.AttrScrape: inventory.Text("http 9000 /metrics")}})
	model.Apply(inventory.Observation{Kind: inventory.Related, At: at,
		Entity: pod, Relation: inventory.OwnedBy,
		Targets: []inventory.EntityID{dep}})
	reads := 0
	s := Sources{Model: model,
		Wait: func(context.Context, time.Duration) error { return nil },
		Pages: func(context.Context, string, string, string, string) (
			[]byte, bool) {
			reads++
			return []byte(`http_requests_total{code="500"} ` +
				strconv.Itoa(reads)), true
		}}
	p := incident.Incident{Root: dep}
	checks := trafficChecks(s, p)
	require.Len(t, checks, 1)
	got := checks[0].read(context.Background(), s, p)
	require.Len(t, got, 1)
	assert.Equal(t, "1 of 1", got[0].Facts[1].Value)
	s.Pages = nil
	assert.Empty(t, trafficChecks(s, p))
}

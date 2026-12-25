package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestGatewayEvidenceQuotesCounts(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	id := inventory.CoreID(kube.KindService, "shop", "orders")
	model.Apply(inventory.Observation{Kind: inventory.Observed,
		At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Entity: id,
		Attributes: map[string]inventory.Value{
			kube.AttrGatewayRequests: inventory.Number(40),
			kube.AttrGatewayErrors:   inventory.Number(37),
			kube.AttrGatewayTimeouts: inventory.Number(2),
		}})
	e, _ := model.Entity(id)
	got := GatewayEvidence(e)
	assert.Equal(t, "37 of 40", got[0].Value)
	assert.Equal(t, "5xx 37, of them 504 2", got[1].Value)
	assert.Nil(t, GatewayEvidence(inventory.Entity{ID: id}))
}

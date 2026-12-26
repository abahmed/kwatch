package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestHandoverClosesARestoredIncident(t *testing.T) {
	grace := 10 * time.Minute
	r, svc, down := restoredServiceRigWith(t, Config{}, grace)
	r.cause(svc, entity(kube.KindDeployment, "frontend"), "crashes")
	r.raise(at(time.Minute), down)
	var superseded bool
	for now := time.Minute; now <= grace+time.Minute; now +=
		10 * time.Second {
		for _, d := range r.tick(at(now)) {
			superseded = superseded || d.Reason == ReasonSuperseded
		}
	}
	assert.True(t, superseded)
}

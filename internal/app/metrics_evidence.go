package app

import (
	"context"

	"github.com/abahmed/kwatch/internal/inventory"
)

// submitEvidence hands the metric evidence an investigation read to
// the engine through the recorded submit, so a flight recording holds
// it and a replay reads what the live run did. The investigator is
// built before the engine, so the submit is bound here and set once
// the sources are built; evidence that arrives before is dropped.
func (p *pipelineBuild) submitEvidence(
	ctx context.Context, observations ...inventory.Observation,
) {
	if p.evidence != nil {
		p.evidence(ctx, observations...)
	}
}

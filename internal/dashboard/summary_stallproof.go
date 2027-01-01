package dashboard

import (
	"cmp"
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/redact"
)

// stallReading is the pressure reading a node finding stands on: the
// share of the last minute its tasks waited, on what, and since when.
type stallReading struct {
	node, resource, share string
	since                 time.Time
}

// stallsOf reads the pressure readings of p's failing node members,
// by node name.
func stallsOf(p incident.Incident) []stallReading {
	var out []stallReading
	for _, f := range p.Members {
		share := evidenceOf(f, detection.EvidenceStalled)
		if f.Advisory || f.Entity.Kind != kube.KindNode || share == "" {
			continue
		}
		out = append(out, stallReading{node: f.Entity.Name,
			resource: evidenceOf(f, detection.EvidenceStalledOn),
			share:    redact.Evidence(share), since: f.Since})
	}
	slices.SortFunc(out, func(a, b stallReading) int {
		return cmp.Or(cmp.Compare(a.node, b.node),
			cmp.Compare(a.resource, b.resource))
	})
	return out
}

// stallProof lists the nodes whose tasks stall, with the share of the
// last minute they waited.
func stallProof(d *IncidentDetail) []SummaryProof {
	out := make([]SummaryProof, 0, len(d.stalls))
	for _, s := range d.stalls {
		text := "Tasks on node " + s.node + " stalled"
		if s.resource != "" {
			text = "Tasks on node " + s.node + " waited for " + s.resource
		}
		out = append(out, SummaryProof{Kind: "node", Text: text,
			Detail: s.share, At: s.since})
	}
	return out
}

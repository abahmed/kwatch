package scenarios

import (
	"fmt"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// rootsOf lists the roots of the incidents.
func rootsOf(incidents []incident.Incident) []inventory.EntityID {
	roots := make([]inventory.EntityID, 0, len(incidents))
	for _, in := range incidents {
		roots = append(roots, in.Root)
	}
	return roots
}

// missingPlants lists the planted roots no incident has.
func missingPlants(
	plants []inventory.EntityID, incidents []incident.Incident,
) []inventory.EntityID {
	var missing []inventory.EntityID
	for _, plant := range plants {
		found := false
		for _, root := range rootsOf(incidents) {
			found = found || root == plant
		}
		if !found {
			missing = append(missing, plant)
		}
	}
	return missing
}

// strayRoots lists the incident roots that are not planted: what the
// background churn raised by itself.
func strayRoots(
	plants []inventory.EntityID, incidents []incident.Incident,
) []inventory.EntityID {
	var strays []inventory.EntityID
	for _, root := range rootsOf(incidents) {
		planted := false
		for _, plant := range plants {
			planted = planted || root == plant
		}
		if !planted {
			strays = append(strays, root)
		}
	}
	return strays
}

func ms(d time.Duration) string {
	return fmt.Sprintf("%.1fms", float64(d)/float64(time.Millisecond))
}

// report logs what a scale run measured, one value per line, so a
// budget can be chosen from it.
func (m *scaleMeasure) report(t testing.TB) {
	t.Helper()
	p := m.profile
	t.Logf("profile %s: %d nodes, %d pods, %d deployments; "+
		"%d observations listed, %d in %v of churn", p.name, p.nodes,
		p.pods(), p.deployments, len(m.gen.log.Entries)-m.gen.churn,
		m.gen.churn, p.churn)
	t.Logf("CPU while busy: %.1f%% of one core (%s total)",
		100*m.busyCPU(), ms(sumDurations(m.churnLooks)))
	t.Logf("look CPU, churn: p50 %s p99 %s max %s (%d looks)",
		ms(percentile(m.churnLooks, 0.5)),
		ms(percentile(m.churnLooks, 0.99)),
		ms(percentile(m.churnLooks, 1)), len(m.churnLooks))
	t.Logf("look CPU, initial list: p50 %s p99 %s max %s (%d looks)",
		ms(percentile(m.listLooks, 0.5)), ms(percentile(m.listLooks, 0.99)),
		ms(percentile(m.listLooks, 1)), len(m.listLooks))
	t.Logf("live heap %.1f MiB, in use %.1f MiB (%.0f bytes per entity)",
		m.heapMiB, m.inuseMiB,
		m.heapMiB*(1<<20)/float64(max(m.model.Entities, 1)))
	t.Logf("per observation: %.0f allocations, %.0f bytes", m.mallocs,
		m.bytes)
	t.Logf("model: %+v", m.model)
	t.Logf("incidents %d, decisions %d, roots %v, missing %v, stray %v",
		len(m.incidents), m.decisions, rootsOf(m.incidents),
		missingPlants(m.gen.plants, m.incidents),
		strayRoots(m.gen.plants, m.incidents))
}

func sumDurations(d []time.Duration) time.Duration {
	var total time.Duration
	for _, v := range d {
		total += v
	}
	return total
}

// busyCPU is the share of one core the engine used over the busy
// period: CPU time per simulated second.
func (m *scaleMeasure) busyCPU() float64 {
	span := time.Duration(len(m.churnLooks)) * m.profile.look
	if span == 0 {
		return 0
	}
	return float64(sumDurations(m.churnLooks)) / float64(span)
}

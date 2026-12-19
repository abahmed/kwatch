package announce

import (
	"context"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// pageStartupMember pages d, a page-tier member of the startup summary,
// to the paging tools alone. The summary is a hold like the namespace
// outage's (outage.go): a namespace's first page-tier member pages at
// once, and the later ones that could be part of an outage wait for the
// verdict (settleStartupPages) instead of paging one each.
func (c *Collector) pageStartupMember(
	ctx context.Context, now time.Time, d incident.Decision,
) {
	s := &c.Startup
	ns := d.Incident.Root.Namespace
	if d.Incident.Standalone() && ns != "" {
		if s.pagedNS[ns] {
			s.deferred = append(s.deferred, d.Incident.ID)
			return
		}
		if s.pagedNS == nil {
			s.pagedNS = map[string]bool{}
		}
		s.pagedNS[ns] = true
	}
	c.pageOnly(ctx, now, d, "startup summary")
}

// settleStartupPages decides the pages that pageStartupMember held back
// when the summary closes: the members of a namespace that is an
// outage are covered by the page that went out first (they notify, as
// the members of a roll-up do), and the others page after all.
func (c *Collector) settleStartupPages(ctx context.Context, now time.Time) {
	s := &c.Startup
	for _, id := range s.deferred {
		i := s.indexOf(id)
		if i < 0 {
			continue // resolved before anyone was told
		}
		d := s.Collected[i]
		if c.pagedAlready(d) {
			continue
		}
		if c.startupOutage(d.Incident.Root.Namespace) {
			c.env.Incidents.HoldPage(id)
			continue
		}
		c.pageOnly(ctx, now, d, "startup summary")
	}
	s.deferred, s.pagedNS = nil, nil
}

// startupOutage applies the namespace outage test (isOutage) to the
// incidents the summary collected for namespace.
func (c *Collector) startupOutage(namespace string) bool {
	count := 0
	for _, d := range c.Startup.Collected {
		if d.Incident.Root.Namespace == namespace &&
			d.Incident.Standalone() && d.Incident.Tier >= incident.Notify {
			count++
		}
	}
	return isOutage(count, c.workloadCount(namespace))
}

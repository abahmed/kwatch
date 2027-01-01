package explain

import "github.com/abahmed/kwatch/internal/inventory"

// deferClusterDNS lets the cause behind the cluster DNS servers' failure
// stand for the outage. The cluster DNS is the cause of the clients that
// cannot resolve, but only when nothing explains why its servers fail:
// when another viable candidate (a config map edit, a role, a memory
// limit, a workload flooding it) covers a DNS server, the outage follows
// from that candidate, which takes over the clients' coverage.
func (v *view) deferClusterDNS(viable []scored) []scored {
	var dns *scored
	for i := range viable {
		if viable[i].c.id.Kind == kindClusterDNS {
			dns = &viable[i]
		}
	}
	if dns == nil {
		return viable
	}
	for i := range viable {
		d := viable[i].c
		if d == dns.c || !v.coversDNSServer(d) {
			continue
		}
		return handOverCoverage(viable, dns.c, d)
	}
	return viable
}

// handOverCoverage gives what giver explains (the clients of the cluster
// DNS, the callers of a backend) to d and drops giver from the
// candidates. d explains those failures one step further, through
// giver: the coverage is derived, as a chain's is, so d keeps its own
// row, mode and chain, and is stated with what it explains itself.
func handOverCoverage(viable []scored, giver, d *candidate) []scored {
	for effect, how := range giver.covers {
		if _, covered := d.covers[effect]; !covered {
			d.setCover(effect, coverage{derived: true,
				match: rowMatch{row: chainRow},
				chain: handedChain(d.id, giver.id, effect, how.chain)})
		}
	}
	out := viable[:0:0]
	for _, s := range viable {
		if s.c != giver {
			out = append(out, s)
		}
	}
	return out
}

// handedChain is the chain from d to effect through giver: giver's own
// chain to the effect, after d.
func handedChain(
	d, giver, effect inventory.EntityID, chain []inventory.EntityID,
) []inventory.EntityID {
	if len(chain) == 0 {
		chain = []inventory.EntityID{giver, effect}
	}
	if chain[0] != giver {
		chain = append([]inventory.EntityID{giver}, chain...)
	}
	return append([]inventory.EntityID{d}, chain...)
}

// coversDNSServer reports a candidate, other than the cluster DNS, that
// explains the failure of a cluster DNS server pod with a row of its
// own: a bare failure of the workload (the self row) says nothing more.
func (v *view) coversDNSServer(c *candidate) bool {
	if c.bestMatch().match.row.Name == selfRow.Name {
		// A server that fails by itself, with nothing behind it, is the
		// cluster DNS outage and no more.
		return false
	}
	for _, effect := range c.direct() {
		if pod, ok := v.podOf(effect); ok && v.dnsServer(pod) &&
			effect != c.id {
			return true
		}
	}
	return false
}

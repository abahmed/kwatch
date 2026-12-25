package kube

import "strings"

// trafficCounts are what a gateway counted for one backend since it
// started. Errors are 5xx answers, timeouts the 504 ones among them.
type trafficCounts struct {
	requests, errors, notFound, timeouts float64
	seconds, timed                       float64
}

func (c trafficCounts) failed() float64 { return c.errors + c.notFound }

func (c *trafficCounts) add(o trafficCounts) {
	c.requests += o.requests
	c.errors += o.errors
	c.notFound += o.notFound
	c.timeouts += o.timeouts
	c.seconds += o.seconds
	c.timed += o.timed
}

// since is what was counted after an earlier reading. A counter that
// went back means the proxy restarted: nothing is told.
func (c trafficCounts) since(e trafficCounts) (trafficCounts, bool) {
	d := trafficCounts{c.requests - e.requests, c.errors - e.errors,
		c.notFound - e.notFound, c.timeouts - e.timeouts,
		c.seconds - e.seconds, c.timed - e.timed}
	ok := d.requests >= 0 && d.errors >= 0 && d.notFound >= 0 &&
		d.timeouts >= 0 && d.timed >= 0
	return d, ok
}

// pageCounts reads a gateway's metrics page into counts per backend
// key: "namespace/name", or the product's own name of a backend.
func pageCounts(
	p gatewayProduct, body []byte,
) map[string]*trafficCounts {
	out := map[string]*trafficCounts{}
	at := func(labels map[string]string) *trafficCounts {
		key := p.key(labels)
		if key == "" {
			return nil
		}
		if out[key] == nil {
			out[key] = &trafficCounts{}
		}
		return out[key]
	}
	for _, name := range p.requests {
		forEachMetric(body, name, func(l map[string]string, v float64) {
			if c := at(l); c != nil {
				c.count(p, l[p.code], v)
			}
		})
	}
	p.exactStatus(body, at)
	p.durationCounts(body, at)
	return out
}

// count adds one request counter sample by its status.
func (c *trafficCounts) count(p gatewayProduct, code string, v float64) {
	c.requests += v
	if code == "" {
		return
	}
	if code[0] == '5' {
		c.errors += v
	}
	if p.class {
		return
	}
	switch code {
	case "404":
		c.notFound += v
	case "504":
		c.timeouts += v
	}
}

// exactStatus reads 404 and 504 where the main counter has classes.
func (p gatewayProduct) exactStatus(
	body []byte, at func(map[string]string) *trafficCounts,
) {
	if p.status == "" {
		return
	}
	forEachMetric(body, p.status, func(l map[string]string, v float64) {
		code := l[p.statusLabel]
		if code != "404" && code != "504" {
			return
		}
		if c := at(l); c != nil && code == "404" {
			c.notFound += v
		} else if c != nil {
			c.timeouts += v
		}
	})
}

func (p gatewayProduct) durationCounts(
	body []byte, at func(map[string]string) *trafficCounts,
) {
	for _, name := range p.durations {
		forEachMetric(body, name+"_sum",
			func(l map[string]string, v float64) {
				if c := at(l); c != nil {
					c.seconds += v * p.unit
				}
			})
		forEachMetric(body, name+"_count",
			func(l map[string]string, v float64) {
				if c := at(l); c != nil {
					c.timed += v
				}
			})
	}
}

// key names the backend of one sample. Istio counts a request at both
// proxies: only the caller's side ("source", a gateway) is read.
func (p gatewayProduct) key(labels map[string]string) string {
	if r := labels["reporter"]; p.name == "istio" && r != "source" {
		return ""
	}
	if p.target != "" {
		return labels[p.target]
	}
	ns, name := labels[p.namespace], labels[p.service]
	if ns == "" || name == "" || strings.Contains(name, "/") {
		return ""
	}
	return ns + "/" + name
}

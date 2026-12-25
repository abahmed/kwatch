package observe

import "regexp"

// candidate says which Services may be a backend: the name or the pod
// selector, the ports to try in order and the path prefix of the API on
// that product.
type candidate struct {
	kind Kind
	name *regexp.Regexp
	// selector, when set, is matched against the Service's selector
	// instead of name.
	selector *regexp.Regexp
	ports    []int
	prefix   string
}

// candidates are the products found by Service name and port. A
// candidate only nominates a Service; the cheap read decides.
var candidates = []candidate{
	{kind: KindMetrics,
		name:  regexp.MustCompile(`^prometheus-operated$`),
		ports: []int{9090}},
	{kind: KindMetrics,
		name:  regexp.MustCompile(`-prometheus$|^prometheus(-server)?$`),
		ports: []int{9090, 80}},
	{kind: KindMetrics,
		name:  regexp.MustCompile(`thanos-query(-frontend)?$`),
		ports: []int{9090, 10902}},
	{kind: KindMetrics,
		name:  regexp.MustCompile(`^vmsingle-|victoria-metrics-single`),
		ports: []int{8428}},
	{kind: KindMetrics,
		name:  regexp.MustCompile(`^vmselect-|vmselect$`),
		ports: []int{8481}, prefix: "/select/0/prometheus"},
	{kind: KindMetrics,
		name:  regexp.MustCompile(`mimir-(gateway|query-frontend)$`),
		ports: []int{80, 8080}, prefix: "/prometheus"},
	{kind: KindLogs,
		name:  regexp.MustCompile(`^loki-gateway$`),
		ports: []int{80}},
	{kind: KindLogs,
		name:  regexp.MustCompile(`^loki(-read)?$`),
		ports: []int{3100}},
	// The well-known labels of the charts, for a release whose Service
	// names say nothing (kube-prometheus-stack, prometheus-community,
	// VictoriaMetrics, Thanos).
	{kind: KindMetrics,
		selector: labelled("app.kubernetes.io/name", "prometheus"),
		ports:    []int{9090, 80}},
	{kind: KindMetrics, selector: labelled("app", "prometheus"),
		ports: []int{9090}},
	{kind: KindMetrics, selector: labelled("app.kubernetes.io/name",
		"thanos-query|thanos-query-frontend"),
		ports: []int{9090, 10902}},
	{kind: KindMetrics, selector: labelled("app.kubernetes.io/name",
		"vmsingle|victoria-metrics-single"),
		ports: []int{8429, 8428}},
	{kind: KindMetrics,
		selector: labelled("app.kubernetes.io/name", "vmselect"),
		ports:    []int{8481}, prefix: "/select/0/prometheus"},
}

// labelled matches a selector that has key with one of values.
func labelled(key, values string) *regexp.Regexp {
	return regexp.MustCompile(`(^|,)` + regexp.QuoteMeta(key) +
		`=(` + values + `)(,|$)`)
}

// matches reports whether s may be the candidate's product.
func (c candidate) matches(s Service) bool {
	if c.selector != nil {
		return c.selector.MatchString(s.Selector)
	}
	return c.name.MatchString(s.Name)
}

// nominated lists the endpoints of the Services that match a candidate
// of kind, in candidate order, each once, at most maxProbes.
func (d *Detector) nominated(kind Kind) []Endpoint {
	var out []Endpoint
	if d.services == nil {
		return nil
	}
	services := d.services()
	seen := map[string]bool{}
	for _, c := range candidates {
		for _, s := range services {
			if c.kind != kind || !c.matches(s) {
				continue
			}
			port, ok := firstPort(c.ports, s.Ports)
			if !ok || len(out) == maxProbes || seen[serviceURL(s, port)] {
				continue
			}
			seen[serviceURL(s, port)] = true
			out = append(out, Endpoint{Prefix: c.prefix,
				URL: serviceURL(s, port)})
		}
	}
	return out
}

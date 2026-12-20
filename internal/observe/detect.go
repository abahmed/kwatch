package observe

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"
)

// errNoLabelScheme: the log backend answered, but its labels fit no
// scheme kwatch can query by.
var errNoLabelScheme = errors.New("no usable log label scheme")

// Kind is the query API of a backend.
type Kind string

const (
	// KindMetrics is the Prometheus HTTP API.
	KindMetrics Kind = "metrics"
	// KindLogs is the Loki API.
	KindLogs Kind = "logs"
)

// Tool names as the coverage list shows them.
const (
	ToolMetrics = "Prometheus API"
	ToolLogs    = "Loki API"
)

// States of a backend, in the words of the coverage tool list.
const (
	// StateRead: the backend answered the cheap read.
	StateRead = "read"
	// StateNotReadable: a Service was found but did not answer as the
	// API.
	StateNotReadable = "not_readable"
	// StateNeedsConfig: the backend answered 401 or 403; it needs a
	// token or tenant the configuration has to give.
	StateNeedsConfig = "needs_config"
)

// Service is a Service of the inventory, as detection needs it.
type Service struct {
	Namespace string
	Name      string
	// Ports are the Service ports.
	Ports []int
}

// candidate says which Services may be a backend: the name, the ports
// to try in order and the path prefix of the API on that product.
type candidate struct {
	kind   Kind
	name   *regexp.Regexp
	ports  []int
	prefix string
}

// candidates are the products found by Service name and port. A
// candidate only nominates a Service; the cheap read decides.
var candidates = []candidate{
	{KindMetrics, regexp.MustCompile(`^prometheus-operated$`),
		[]int{9090}, ""},
	{KindMetrics, regexp.MustCompile(`-prometheus$|^prometheus(-server)?$`),
		[]int{9090, 80}, ""},
	{KindMetrics, regexp.MustCompile(`thanos-query(-frontend)?$`),
		[]int{9090, 10902}, ""},
	{KindMetrics, regexp.MustCompile(`^vmsingle-|victoria-metrics-single`),
		[]int{8428}, ""},
	{KindMetrics, regexp.MustCompile(`^vmselect-|vmselect$`),
		[]int{8481}, "/select/0/prometheus"},
	{KindMetrics, regexp.MustCompile(`mimir-(gateway|query-frontend)$`),
		[]int{80, 8080}, "/prometheus"},
	{KindLogs, regexp.MustCompile(`^loki-gateway$`), []int{80}, ""},
	{KindLogs, regexp.MustCompile(`^loki(-read)?$`), []int{3100}, ""},
}

// maxProbes bounds the Services probed per kind in one refresh.
const maxProbes = 4

// Found is a backend a refresh settled on.
type Found struct {
	Kind     Kind
	Endpoint Endpoint
	State    string
	// Scheme is how a log backend labels streams; unset for metrics.
	Scheme LabelScheme
}

// Config is what the operator configured. An empty URL leaves the kind
// to detection.
type Config struct {
	Metrics Endpoint
	Logs    Endpoint
	// Labels override the label names of the log backend.
	Labels LabelScheme
}

// Detector keeps the last finding. Refresh does the reads; the getters
// never do, so an investigation costs no probe.
type Detector struct {
	cfg      Config
	services func() []Service
	now      func() time.Time
	hc       *http.Client
	ttl      time.Duration

	mu         sync.Mutex
	checked    time.Time
	found      map[Kind]Found
	refreshing bool
}

// NewDetector returns a detector. services lists the Services of the
// inventory; now is the clock; a nil hc takes the default client.
func NewDetector(
	cfg Config, services func() []Service, now func() time.Time,
) *Detector {
	return &Detector{cfg: cfg, services: services, now: now,
		ttl: 5 * time.Minute, found: map[Kind]Found{}}
}

// Refresh probes again when the last result is older than its
// lifetime. It is bounded by ctx and RequestTimeout per probe. The
// probes run outside the lock, so the getters never wait on them; a
// refresh that ctx cut short keeps the previous result, and a refresh
// already under way is not repeated.
func (d *Detector) Refresh(ctx context.Context) {
	d.mu.Lock()
	if d.refreshing ||
		(!d.checked.IsZero() && d.now().Sub(d.checked) < d.ttl) {
		d.mu.Unlock()
		return
	}
	d.refreshing = true
	d.mu.Unlock()
	found := map[Kind]Found{}
	for _, kind := range []Kind{KindMetrics, KindLogs} {
		if f, ok := d.settle(ctx, kind); ok {
			found[kind] = f
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.refreshing = false
	if ctx.Err() != nil {
		return
	}
	d.found, d.checked = found, d.now()
}

// settle finds the backend of a kind: the configured one, else the best
// candidate. A configured backend that fails stays reported.
func (d *Detector) settle(ctx context.Context, kind Kind) (Found, bool) {
	if ep := d.configured(kind); ep.URL != "" {
		return d.probe(ctx, kind, ep), true
	}
	var best Found
	var ok bool
	for _, ep := range d.nominated(kind) {
		f := d.probe(ctx, kind, ep)
		if f.State == StateRead {
			return f, true
		}
		if !ok || f.State == StateNeedsConfig {
			best, ok = f, true
		}
	}
	return best, ok
}

func (d *Detector) configured(kind Kind) Endpoint {
	if kind == KindLogs {
		return d.cfg.Logs
	}
	return d.cfg.Metrics
}

// nominated lists the endpoints of the Services that match a candidate
// of kind, in candidate order, at most maxProbes.
func (d *Detector) nominated(kind Kind) []Endpoint {
	var out []Endpoint
	if d.services == nil {
		return nil
	}
	services := d.services()
	for _, c := range candidates {
		for _, s := range services {
			if c.kind != kind || !c.name.MatchString(s.Name) {
				continue
			}
			if port, ok := firstPort(c.ports, s.Ports); ok &&
				len(out) < maxProbes {
				out = append(out, Endpoint{Prefix: c.prefix,
					URL: serviceURL(s, port)})
			}
		}
	}
	return out
}

// firstPort is the first of wanted the Service exposes.
func firstPort(wanted, have []int) (int, bool) {
	for _, p := range wanted {
		if slices.Contains(have, p) {
			return p, true
		}
	}
	return 0, false
}

// probe makes the cheap read of one endpoint and classifies the answer.
func (d *Detector) probe(
	ctx context.Context, kind Kind, ep Endpoint,
) Found {
	f := Found{Kind: kind, Endpoint: ep, State: StateNotReadable}
	client := NewClient(ep, d.hc)
	var err error
	if kind == KindLogs {
		var names []string
		names, err = client.LabelNames(ctx)
		if err == nil {
			var picked bool
			if f.Scheme, picked = PickScheme(names,
				d.cfg.Labels); !picked {
				err = errNoLabelScheme
			}
		}
	} else {
		err = client.BuildInfo(ctx)
	}
	switch {
	case err == nil:
		f.State = StateRead
	case errors.Is(err, ErrAuth):
		f.State = StateNeedsConfig
	}
	return f
}

// Metrics returns the client of the metrics backend, nil when none was
// read.
func (d *Detector) Metrics() *Client {
	f, ok := d.get(KindMetrics)
	if !ok {
		return nil
	}
	return NewClient(f.Endpoint, d.hc)
}

// Logs returns the client of the log backend and how it labels streams;
// nil when none was read or the labels cannot be told.
func (d *Detector) Logs() (*Client, LabelScheme) {
	f, ok := d.get(KindLogs)
	if !ok || !f.Scheme.complete() {
		return nil, LabelScheme{}
	}
	return NewClient(f.Endpoint, d.hc), f.Scheme
}

func (d *Detector) get(kind Kind) (Found, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f, ok := d.found[kind]
	return f, ok && f.State == StateRead
}

// Tool is a backend and its state, for the coverage list.
type Tool struct{ Name, State string }

// Tools lists the backends found, by name; none for a kind nothing was
// found for.
func (d *Detector) Tools() []Tool {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []Tool
	if f, ok := d.found[KindMetrics]; ok {
		out = append(out, Tool{ToolMetrics, f.State})
	}
	if f, ok := d.found[KindLogs]; ok {
		out = append(out, Tool{ToolLogs, f.State})
	}
	return out
}

// WithHTTPClient sets the client every read uses; reads never follow a
// redirect whatever its policy.
func (d *Detector) WithHTTPClient(c *http.Client) *Detector {
	d.hc = c
	return d
}

// serviceURL is the in-cluster address of a Service port. The short
// ".svc" form resolves through the pod's search domains whatever the
// cluster domain is.
func serviceURL(s Service, port int) string {
	return "http://" + s.Name + "." + s.Namespace + ".svc:" +
		strconv.Itoa(port)
}

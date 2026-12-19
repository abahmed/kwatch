package observe

import (
	"net/url"
	"strings"
)

// Summary is one line on what the last refresh found, for the log and
// /status: "metrics: monitoring/prometheus-server; logs: none found".
// A backend that answered but cannot be read says its state. Before the
// first refresh it is empty.
func (d *Detector) Summary() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.checked.IsZero() {
		return ""
	}
	return "metrics: " + describe(d.found, KindMetrics) +
		"; logs: " + describe(d.found, KindLogs)
}

func describe(found map[Kind]Found, kind Kind) string {
	f, ok := found[kind]
	if !ok {
		return "none found"
	}
	out := where(f.Endpoint.URL)
	if f.State != StateRead {
		out += " (" + f.State + ")"
	}
	return out
}

// where names a backend by its address: "namespace/service" for the
// in-cluster form detection builds, else the host.
func where(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return raw
	}
	parts := strings.Split(u.Hostname(), ".")
	if len(parts) >= 3 && parts[2] == "svc" {
		return parts[1] + "/" + parts[0]
	}
	return u.Host
}

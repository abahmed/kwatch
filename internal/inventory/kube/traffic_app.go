package kube

import "strings"

// AppTraffic is what an application's own metrics page counted since it
// started: its requests, the 5xx ones, and the seconds they took.
type AppTraffic struct {
	Requests, Errors float64
	Seconds, Timed   float64
}

// appCounters are the request counters applications commonly publish:
// the name and the label holding the status.
var appCounters = []struct{ metric, label string }{
	{"http_requests_total", "code"},
	{"http_requests_total", "status"},
	{"http_server_requests_seconds_count", "status"},
}

var appHistograms = []string{"http_request_duration_seconds",
	"http_server_requests_seconds"}

// ReadAppTraffic reads an application's page. ok is false when the page
// has no request counter it knows.
func ReadAppTraffic(body []byte) (t AppTraffic, ok bool) {
	for _, c := range appCounters {
		forEachMetric(body, c.metric, func(l map[string]string, v float64) {
			code := l[c.label]
			if code == "" {
				return
			}
			t.Requests, ok = t.Requests+v, true
			if code[0] == '5' {
				t.Errors += v
			}
		})
		if ok {
			break
		}
	}
	for _, name := range appHistograms {
		if sum, found := sumMetric(body, name+"_sum"); found {
			count, _ := sumMetric(body, name+"_count")
			t.Seconds, t.Timed = sum, count
			break
		}
	}
	return t, ok
}

// Since is what was counted after an earlier reading; false when the
// process restarted between them.
func (t AppTraffic) Since(e AppTraffic) (AppTraffic, bool) {
	d := AppTraffic{t.Requests - e.Requests, t.Errors - e.Errors,
		t.Seconds - e.Seconds, t.Timed - e.Timed}
	return d, d.Requests >= 0 && d.Errors >= 0 && d.Timed >= 0
}

// ScrapeTarget is where a pod asks to be scraped; false when it does not.
func ScrapeTarget(scrape string) (scheme, port, path string, ok bool) {
	f := strings.Fields(scrape)
	if len(f) != 3 {
		return "", "", "", false
	}
	return f[0], f[1], f[2], true
}

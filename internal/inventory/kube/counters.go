package kube

import (
	"bufio"
	"bytes"
	"strconv"
	"strings"
	"sync"
	"time"
)

// counterRates turns monotonically increasing counters into per-second
// rates between polls. A counter that went backwards (a restart) resets.
type counterRates struct {
	mu       sync.Mutex
	previous map[string]counterSample
}

type counterSample struct {
	at    time.Time
	value float64
}

func newCounterRates() *counterRates {
	return &counterRates{previous: map[string]counterSample{}}
}

// rate records value for key and returns the rate since the last sample.
func (c *counterRates) rate(
	key string, at time.Time, value float64,
) (float64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	previous, ok := c.previous[key]
	c.previous[key] = counterSample{at: at, value: value}
	seconds := at.Sub(previous.at).Seconds()
	if !ok || seconds <= 0 || value < previous.value {
		return 0, false
	}
	return (value - previous.value) / seconds, true
}

// meanRate records a histogram's sum and count for key and returns the
// mean value of the observations made since the last sample.
func (c *counterRates) meanRate(
	key string, at time.Time, sum, count float64,
) (float64, bool) {
	sumRate, ok1 := c.rate(key+"/sum", at, sum)
	countRate, ok2 := c.rate(key+"/count", at, count)
	if !ok1 || !ok2 || countRate <= 0 {
		return 0, false
	}
	return sumRate / countRate, true
}

// forgetBefore drops counters last sampled before cutoff, so containers
// and nodes that went away do not keep their samples forever.
func (c *counterRates) forgetBefore(cutoff time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, sample := range c.previous {
		if sample.at.Before(cutoff) {
			delete(c.previous, key)
		}
	}
}

// throttleRatios parses cAdvisor output into the share of CFS periods
// each container spent throttled since the previous poll. cAdvisor may
// report two cgroups for a just-restarted container; the one with the
// most periods is the live one.
func (c *counterRates) throttleRatios(
	body []byte, at time.Time,
) map[string]float64 {
	out := map[string]float64{}
	for key, pairs := range parseThrottleSamples(body) {
		id, live := liveCgroup(pairs)
		// The cgroup is part of the key: when the live one changes, its
		// counters are not comparable with the previous one's.
		throttled, ok1 := c.rate("throttled/"+key+"/"+id, at, live.throttled)
		periods, ok2 := c.rate("periods/"+key+"/"+id, at, live.periods)
		if ok1 && ok2 && periods > 0 {
			out[key] = 100 * throttled / periods
		}
	}
	return out
}

// periodPair holds the two CFS counters of one cgroup.
type periodPair struct{ throttled, periods float64 }

// parseThrottleSamples groups CFS counters by container, then by cgroup id.
func parseThrottleSamples(body []byte) map[string]map[string]periodPair {
	byID := map[string]map[string]periodPair{}
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		name, labels, value, ok := metricLine(scanner.Text())
		if !ok || !isCFSMetric(name) {
			continue
		}
		key := labels["namespace"] + "/" + labels["pod"] + "/" +
			labels["container"]
		if byID[key] == nil {
			byID[key] = map[string]periodPair{}
		}
		p := byID[key][labels["id"]]
		if name == "container_cpu_cfs_periods_total" {
			p.periods = value
		} else {
			p.throttled = value
		}
		byID[key][labels["id"]] = p
	}
	return byID
}

func isCFSMetric(name string) bool {
	return name == "container_cpu_cfs_throttled_periods_total" ||
		name == "container_cpu_cfs_periods_total"
}

// liveCgroup picks the cgroup with the most periods and returns its id.
func liveCgroup(pairs map[string]periodPair) (string, periodPair) {
	var live periodPair
	liveID := ""
	for id, p := range pairs {
		if p.periods > live.periods {
			live, liveID = p, id
		}
	}
	return liveID, live
}

// forEachMetric calls visit with the labels and value of every sample
// of one metric name.
func forEachMetric(
	body []byte, wanted string,
	visit func(labels map[string]string, value float64),
) {
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		if name, labels, value, ok := metricLine(scanner.Text()); ok &&
			name == wanted {
			visit(labels, value)
		}
	}
}

// sumMetric adds every sample of one metric name.
func sumMetric(body []byte, wanted string) (float64, bool) {
	return sumMetricWhere(body, wanted, nil)
}

// nodeEvictions counts the pods a kubelet evicted because its node ran
// short. A pod evicted for passing its own storage limit (the signals
// that end in ".limit") says nothing of the node, and adds nothing.
func nodeEvictions(body []byte) (float64, bool) {
	return sumMetricWhere(body, "kubelet_evictions",
		func(labels map[string]string) bool {
			return !strings.HasSuffix(labels["eviction_signal"], ".limit")
		})
}

// sumMetricWhere adds the samples of one metric whose labels counts
// accepts, nil for all, and reports whether the metric has any sample.
func sumMetricWhere(
	body []byte, wanted string, counts func(map[string]string) bool,
) (float64, bool) {
	total, found := 0.0, false
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		name, labels, value, ok := metricLine(scanner.Text())
		if !ok || name != wanted {
			continue
		}
		found = true
		if counts == nil || counts(labels) {
			total += value
		}
	}
	return total, found
}

// metricLine parses one Prometheus text-format sample.
func metricLine(line string) (string, map[string]string, float64, bool) {
	if line == "" || strings.HasPrefix(line, "#") {
		return "", nil, 0, false
	}
	name, rest := line, ""
	labels := map[string]string{}
	if open := strings.IndexByte(line, '{'); open >= 0 {
		end := labelsEnd(line, open)
		if end < 0 {
			return "", nil, 0, false
		}
		name, rest = line[:open], line[end+1:]
		for _, pair := range splitLabels(line[open+1 : end]) {
			key, value, ok := strings.Cut(pair, "=")
			if ok {
				labels[key] = strings.Trim(value, `"`)
			}
		}
	} else if space := strings.IndexByte(line, ' '); space >= 0 {
		name, rest = line[:space], line[space:]
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", nil, 0, false
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	return name, labels, value, err == nil
}

// labelsEnd finds the "}" that closes the label set opened at open,
// skipping braces inside quoted values. An OpenMetrics exemplar after the
// value has its own braces, so the last "}" of the line is not the one.
func labelsEnd(line string, open int) int {
	quoted := false
	for i := open + 1; i < len(line); i++ {
		switch {
		case line[i] == '\\' && quoted:
			i++
		case line[i] == '"':
			quoted = !quoted
		case line[i] == '}' && !quoted:
			return i
		}
	}
	return -1
}

// splitLabels splits a label set on commas outside quotes.
func splitLabels(set string) []string {
	var out []string
	quoted, start := false, 0
	for i, r := range set {
		switch {
		case r == '"' && (i == 0 || set[i-1] != '\\'):
			quoted = !quoted
		case r == ',' && !quoted:
			out = append(out, set[start:i])
			start = i + 1
		}
	}
	if start < len(set) {
		out = append(out, set[start:])
	}
	return out
}

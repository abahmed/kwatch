package investigate

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

const (
	// queueWindow is how far back the earlier number is read.
	queueWindow = time.Hour
	queueStep   = time.Minute
	// queueStale is the oldest a last sample may be to count as now.
	queueStale = 5 * time.Minute
	// maxQueueFacts bounds the queues one message names.
	maxQueueFacts = 2
)

func quoteLabel(v string) string { return observe.QuoteLabel(v) }

// queueChecks is the check of the queues tied to the incident's
// workload; none without a metrics backend or a tie. It never raises an
// incident: it adds numbers to one that exists.
func queueChecks(s Sources, p incident.Incident) []check {
	if s.Metrics == nil || len(queueRefs(s, p)) == 0 {
		return nil
	}
	return []check{{name: incident.CheckMetricsQueue,
		title: "Queues, from metrics", budget: apiReadBudget,
		summary: readQueues, adds: true, quiet: true, silent: true,
		applies: func(incident.Incident, inventory.Reader) bool {
			return true
		}}}
}

// readQueues words the queues that have messages waiting. A queue that
// is empty, or that the backend does not know, says nothing.
func readQueues(
	ctx context.Context, s Sources, p incident.Incident,
) Result {
	var out Result
	end := windowEnd(s, p)
	if end.IsZero() {
		return out
	}
	for _, ref := range queueRefs(s, p) {
		for _, text := range queueTexts(ctx, s, ref, end) {
			if len(out.Evidence) < maxQueueFacts {
				out.Evidence = append(out.Evidence, incident.Fact{
					Kind: incident.FactQueue, Text: text})
			}
		}
	}
	return out
}

// queueTexts asks each source of the ref's role until one answers.
func queueTexts(
	ctx context.Context, s Sources, ref queueRef, end time.Time,
) []string {
	for _, source := range queueSources {
		if source.role != ref.Role {
			continue
		}
		series := queueSeries(ctx, s, source, source.waiting, ref, end)
		if len(series) > 0 {
			return wordQueues(ctx, s, source, ref, series, end)
		}
	}
	return nil
}

func queueSeries(
	ctx context.Context, s Sources, source queueSource, metric string,
	ref queueRef, end time.Time,
) []observe.Series {
	out, err := s.Metrics(ctx, source.query(metric, ref.Name),
		end.Add(-queueWindow), end, queueStep)
	if err != nil {
		noteBackendFailure("metrics", err)
		return nil
	}
	return out
}

// wordQueues words every series with messages waiting now.
func wordQueues(
	ctx context.Context, s Sources, source queueSource, ref queueRef,
	waiting []observe.Series, end time.Time,
) []string {
	var unacked, consumers []observe.Series
	if source.unacked != "" {
		unacked = queueSeries(ctx, s, source, source.unacked, ref, end)
	}
	if source.consumers != "" {
		consumers = queueSeries(
			ctx, s, source, source.consumers, ref, end)
	}
	var out []string
	for _, one := range sortedQueues(waiting) {
		now, ok := latest(one, end)
		if !ok || now < 1 {
			continue
		}
		parts := []string{count(now) + " " + waitingWords(ref.Role)}
		if n, ok := matched(unacked, one, end); ok && n >= 1 {
			parts = append(parts, count(n)+" unacked")
		}
		if before, ok := earlier(one, end); ok {
			parts = append(parts, count(before)+" one hour earlier")
		}
		if n, ok := matched(consumers, one, end); ok {
			parts = append(parts, plural(int(n), "consumer"))
		}
		out = append(out, queueSubject(ref, one.Labels)+": "+
			strings.Join(parts, ", "))
	}
	return out
}

func waitingWords(role string) string {
	if role == kube.QueueRoleQueue {
		return "messages ready"
	}
	return "messages waiting"
}

// queueSubject names what is counted and the fact that ties it to the
// workload.
func queueSubject(ref queueRef, labels map[string]string) string {
	what := "Queue " + ref.Name
	if vhost := labels["vhost"]; vhost != "" && vhost != "/" {
		what += " (vhost " + vhost + ")"
	}
	if ref.Role != kube.QueueRoleQueue {
		group := labels["consumergroup"] + labels["consumer_group"]
		what = "Consumer group " + group
		if topic := labels["topic"]; topic != "" {
			what += " on topic " + topic
		}
	}
	return fmt.Sprintf("%s, named in the %s of %s", what, ref.tie,
		ref.workload.Name)
}

// latest is the last sample, when it is recent enough to be now.
func latest(s observe.Series, end time.Time) (float64, bool) {
	if len(s.Points) == 0 {
		return 0, false
	}
	last := s.Points[len(s.Points)-1]
	return last.Value, !last.At.Before(end.Add(-queueStale))
}

// earlier is the first sample, when it is from about an hour before.
func earlier(s observe.Series, end time.Time) (float64, bool) {
	first := s.Points[0]
	return first.Value,
		!first.At.After(end.Add(-queueWindow + 2*queueStep))
}

// matched is the latest sample of the series with the labels of want.
func matched(
	all []observe.Series, want observe.Series, end time.Time,
) (float64, bool) {
	for _, s := range all {
		if subsetOf(s.Labels, want.Labels) {
			return latest(s, end)
		}
	}
	return 0, false
}

// subsetOf reports whether every label of a is in b with the same
// value: consumers are counted per group, lag per group and topic.
func subsetOf(a, b map[string]string) bool {
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// plural writes "0 consumers", "1 consumer".
func plural(n int, word string) string {
	if n != 1 {
		word += "s"
	}
	return strconv.Itoa(n) + " " + word
}

// count writes a whole number with no unit; negative values (an unknown
// offset) are never passed here.
func count(v float64) string {
	return strconv.FormatInt(int64(math.Round(math.Max(v, 0))), 10)
}

// sortedQueues orders series by their labels, so a message is the same
// whatever order the backend answers in.
func sortedQueues(in []observe.Series) []observe.Series {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b observe.Series) int {
		return strings.Compare(fmt.Sprint(a.Labels), fmt.Sprint(b.Labels))
	})
	return out
}

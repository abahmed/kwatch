package detectors

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// dnsSlowMillis is an average answer time of the cluster DNS that delays
// every new connection of every program: a lookup takes a few
// milliseconds, and one name is often looked up several times.
const dnsSlowMillis = 500.0

// slowDNS reports a cluster DNS that answers slowly for
// DefaultProbeFailing. It names the resolver it forwards to when that one
// takes most of the time.
func slowDNS(ctx detection.Context, e inventory.Entity) []detection.Finding {
	answer, ok1 := number(e, kube.AttrDNSAnswerMillis)
	requests, ok2 := number(e, kube.AttrDNSRequestRate)
	if !ok1 || !ok2 || answer < dnsSlowMillis || requests < minRequestRate {
		return nil
	}
	since := ctx.Onset("dns-slow", valueSince(e, kube.AttrDNSAnswerMillis))
	if !sustained(ctx, "dns-slow", since, DefaultProbeFailing) {
		return nil
	}
	summary := "Cluster DNS takes " + millisWords(answer) +
		" to answer on average"
	if to, taken := dnsUpstreamBehind(e, answer); to != "" {
		summary += "; the resolver it forwards to, " + to + ", takes " +
			millisWords(taken)
	}
	return []detection.Finding{{
		Reason: reasons.CoreDNSSlow, Severity: detection.Warning,
		Since: since, Summary: summary,
	}}
}

// dnsUpstreamBehind is the resolver that is at least as slow as the
// cluster DNS's own average, and how long it takes.
func dnsUpstreamBehind(
	e inventory.Entity, answer float64,
) (string, float64) {
	taken, ok := number(e, kube.AttrDNSUpstreamMillis)
	if !ok || taken < answer {
		return "", 0
	}
	return text(e, kube.AttrDNSUpstreamSlow), taken
}

// withDNSUpstream adds to findings about failing lookups the resolvers
// that fail the cluster DNS's own health check.
func withDNSUpstream(
	e inventory.Entity, findings []detection.Finding,
) []detection.Finding {
	down := text(e, kube.AttrDNSUpstreamDown)
	if down == "" {
		return findings
	}
	word := "resolver "
	if strings.Contains(down, ",") {
		word = "resolvers "
	}
	for i := range findings {
		findings[i].Summary += "; it gets no answer from the " + word +
			strings.ReplaceAll(down, ",", " and ") + " it forwards to"
	}
	return findings
}

// millisWords writes milliseconds as a reader says them: "640ms", "2.1s".
func millisWords(ms float64) string {
	if ms < 1000 {
		return fmt.Sprintf("%.0fms", ms)
	}
	seconds := math.Round(ms/100) / 10
	return (time.Duration(seconds*10) * time.Second / 10).String()
}

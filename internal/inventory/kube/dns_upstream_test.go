package kube

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

// dnsTimesPage is a CoreDNS page: answers and their total seconds, and
// for one resolver the same plus its failed health checks.
func dnsTimesPage(
	answers int, seconds float64, asked int, waited float64, failures int,
) []byte {
	const asks = `coredns_proxy_request_duration_seconds_%s` +
		`{rcode="NOERROR",to="10.0.0.2:53"} `
	return []byte(fmt.Sprintf(
		`coredns_dns_request_duration_seconds_sum{zone="."} %g`+"\n"+
			`coredns_dns_request_duration_seconds_count{zone="."} %d`+"\n"+
			fmt.Sprintf(asks, "sum")+"%g\n"+
			fmt.Sprintf(asks, "count")+"%d\n"+
			`coredns_proxy_healthcheck_failures_total`+
			`{proxy_name="forward",to="10.0.0.2:53"} %d`+"\n",
		seconds, answers, waited, asked, failures))
}

func TestDNSTimesNameTheResolverBehindSlowAnswers(t *testing.T) {
	p := NewProber(ProbeConfig{})
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	round := func(pages map[string][]byte) map[string]inventory.Value {
		attrs := map[string]inventory.Value{}
		now = now.Add(30 * time.Second)
		p.dnsTimes(pages, attrs, now)
		return attrs
	}
	assert.Empty(t, round(map[string][]byte{
		"10.1.0.1": dnsTimesPage(100, 1, 10, 0.5, 4)}), "a first sample")

	got := round(map[string][]byte{
		"10.1.0.1": dnsTimesPage(200, 151, 60, 150.5, 9)})
	assert.InDelta(t, 1500, numberIn(got, AttrDNSAnswerMillis), 0.01)
	assert.InDelta(t, 3000, numberIn(got, AttrDNSUpstreamMillis), 0.01)
	assert.Equal(t, "10.0.0.2:53", got[AttrDNSUpstreamSlow].AsText())
	assert.Equal(t, "10.0.0.2:53", got[AttrDNSUpstreamDown].AsText())

	got = round(map[string][]byte{
		"10.1.0.1": dnsTimesPage(300, 152, 60, 150.5, 9)})
	assert.InDelta(t, 10, numberIn(got, AttrDNSAnswerMillis), 0.01)
	assert.NotContains(t, got, AttrDNSUpstreamSlow, "it was not asked")
	assert.NotContains(t, got, AttrDNSUpstreamDown, "no new failure")
}

func TestDNSTimesOfAServerWithoutThemAreAbsent(t *testing.T) {
	p := NewProber(ProbeConfig{})
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 3 {
		attrs := map[string]inventory.Value{}
		p.dnsTimes(map[string][]byte{"10.1.0.1": dnsPage(100 * i)}, attrs,
			now.Add(time.Duration(i)*30*time.Second))
		assert.Empty(t, attrs)
	}
}

func numberIn(attrs map[string]inventory.Value, name string) float64 {
	n, _ := attrs[name].AsNumber()
	return n
}

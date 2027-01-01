package explain

import "testing"

// The Go resolver's timeout without a server ("lookup db: i/o
// timeout") is a DNS failure only when a host comes between "lookup"
// and the colon, whatever the joined text puts before it. A program's
// own "session lookup failed: i/o timeout" is a call it made.
func TestServerlessLookupTimeoutNeedsAHost(t *testing.T) {
	for _, text := range []string{
		"lookup api.partner.example: i/o timeout",
		"Readiness probe failed: lookup db: i/o timeout",
		"pulling image: dial tcp: lookup mirror.zone-c.internal: " +
			"i/o timeout",
		"level=error err=\"dial tcp: lookup db-a.shop.svc.cluster.local.: " +
			"i/o timeout\"",
		"first line\nlookup db-a: i/o timeout",
		"container keeps crashing and is restarting with back-off " +
			"lookup api.partner.example: i/o timeout back-off 5m0s",
	} {
		if !hasSignal(SignalDNS, text) {
			t.Errorf("%q must match", text)
		}
	}
	for _, text := range []string{
		"session lookup failed: i/o timeout",
		"user lookup failed: i/o timeout",
		"cache: lookup failed: i/o timeout",
		"lookup error: i/o timeout",
		"lookup of user 42: i/o timeout",
	} {
		if hasSignal(SignalDNS, text) {
			t.Errorf("%q must not match", text)
		}
	}
}

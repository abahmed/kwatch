package failtext

import (
	"strings"
	"testing"
)

// The same failure in each runtime names the same host.
func TestLookupNamesTheHostInEveryRuntime(t *testing.T) {
	for _, line := range []string{
		"dial tcp: lookup orders-db on 10.96.0.10:53: no such host",
		"getaddrinfo ENOTFOUND orders-db",
		"java.net.UnknownHostException: orders-db: Name or service not known",
		"Name or service not known (orders-db:5432)",
		"psql: orders-db: Name or service not known",
		"php_network_getaddresses: getaddrinfo for orders-db failed: " +
			"Name or service not known",
		`could not translate host name "orders-db" to address: ` +
			"Name or service not known",
		"ERROR 2005 (HY000): Unknown MySQL server host 'orders-db' (-2)",
		"curl: (6) Could not resolve host: orders-db",
		"NameResolutionError: Failed to resolve 'orders-db' " +
			"([Errno -2] Name or service not known)",
		"DNS resolution failed for orders-db:5432: C-ares status is not " +
			"ARES_SUCCESS qtype=A name=orders-db is_balancer=0: Domain " +
			"name not found",
		"redis.exceptions.ConnectionError: Error -2 connecting to " +
			"orders-db:6379. Name or service not known.",
	} {
		found, missing := Lookup(strings.ToLower(line))
		if found != "orders-db" || !missing {
			t.Errorf("%q names host %q", line, found)
		}
	}
}

func TestLookupWithoutAnAnswerDoesNotCallTheNameMissing(t *testing.T) {
	for _, line := range []string{
		"getaddrinfo EAI_AGAIN orders-db",
		"Failed to resolve 'orders-db' ([Errno -3] Temporary failure " +
			"in name resolution)",
		"redis.exceptions.ConnectionError: Error -3 connecting to " +
			"orders-db:6379. Temporary failure in name resolution.",
	} {
		host, missing := Lookup(strings.ToLower(line))
		if host != "orders-db" || missing {
			t.Errorf("%q: host %q, missing %v", line, host, missing)
		}
	}
	if host, _ := Lookup("server.go:12: handler failed"); host != "" {
		t.Errorf("a line with no lookup names %q", host)
	}
}

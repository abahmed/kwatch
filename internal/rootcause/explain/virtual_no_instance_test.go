package explain

import (
	"strings"
	"testing"
)

func TestInstanceOfReadsTheServiceALoadBalancerNames(t *testing.T) {
	for line, want := range map[string]string{
		"No servers available for service: orders": "orders",
		"Load balancer does not contain an instance for the service " +
			"orders": "orders",
		"Load balancer does not have available server for client: " +
			"orders": "orders",
		"Service Instance cannot be null": "",
	} {
		got := ""
		if m := instanceOf.FindStringSubmatch(
			strings.ToLower(line)); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("%q names %q, want %q", line, got, want)
		}
	}
}

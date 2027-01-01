package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
)

// A name that did not resolve, or a DNS server that did not answer, is
// no fault of the dependency the name stands for: Node and redis-py
// word it otherwise than Go, and a healthy Service is never blamed.
func TestFailedLookupDoesNotBlameAHealthyDependency(t *testing.T) {
	for _, line := range []string{
		"Error: getaddrinfo EAI_AGAIN redis",
		"Error: getaddrinfo ENOTFOUND redis",
		"redis.exceptions.ConnectionError: Error -3 connecting to " +
			"redis:6379. Temporary failure in name resolution.",
		"redis.exceptions.ConnectionError: Error -2 connecting to " +
			"redis:6379. Name or service not known.",
		"Failed to connect to Redis at redis:6379: Temporary failure " +
			"in name resolution",
	} {
		f := newFixture(t)
		_, api, _ := redisFixture(f, 1, 1)
		for _, pod := range api {
			f.failError(containerOf(pod), detection.ModeCrashLoop, line)
		}
		c, ok := f.explain().CauseOf(containerOf(api[0]))
		if ok && c.Row == DependencyLogRow {
			t.Errorf("%q blamed %v (%s)", line, c.Root, c.Mode)
		}
	}
}

// A lookup no DNS server answered says nothing of the dependency, with
// or without a Service of that name.
func TestUnansweredLookupDoesNotBlameTheDependencyKind(t *testing.T) {
	f := newFixture(t)
	id := crashAll(f, "shop", "api", 2,
		"Error: getaddrinfo EAI_AGAIN rabbitmq")[0]
	if c, ok := f.explain().CauseOf(id); ok && c.Row == DependencyLogRow {
		t.Errorf("blamed %v (%s)", c.Root, c.Mode)
	}
}

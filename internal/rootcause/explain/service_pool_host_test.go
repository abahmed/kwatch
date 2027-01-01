package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
)

// Python's requests and urllib3 name the host and port apart:
// "HTTPConnectionPool(host='redis', port=6379)". The Service is the
// one called, as with "redis:6379".
func TestPoolHostNamesTheCalledService(t *testing.T) {
	for _, line := range []string{
		"requests.exceptions.ConnectionError: HTTPConnectionPool(" +
			"host='redis', port=6379): Max retries exceeded with url: " +
			"/ping (Caused by NewConnectionError('<urllib3.connection." +
			"HTTPConnection object at 0x7f2b1c>: Failed to establish a " +
			"new connection: [Errno 111] Connection refused'))",
		"urllib3.exceptions.MaxRetryError: HTTPConnectionPool(" +
			"host='redis', port=6379): Max retries exceeded with url: " +
			"/ping (Caused by ProtocolError('Connection aborted.', " +
			"ConnectionRefusedError(111, 'Connection refused')))",
	} {
		f := newFixture(t)
		_, api, _ := redisFixture(f, 0, 0)
		for _, pod := range api {
			f.failError(containerOf(pod), detection.ModeCrashLoop, line)
		}
		c, ok := f.explain().CauseOf(containerOf(api[0]))
		if !ok || c.Root.String() != "service/shop/redis" {
			t.Errorf("%.60q: blamed %v (%s), want service/shop/redis",
				line, c.Root, c.Row)
		}
	}
}

// The pool's host and port are an endpoint and a dependency's address.
func TestPoolHostIsAnEndpoint(t *testing.T) {
	line := "requests.exceptions.ConnectionError: HTTPSConnectionPool(" +
		"host='api.example.com', port=443): Max retries exceeded with " +
		"url: /v1 (Caused by NewConnectionError('Failed to establish a " +
		"new connection: [Errno 111] Connection refused'))"
	if call, ok := endpointIn(line); !ok ||
		call.endpoint != "api.example.com:443" {
		t.Errorf("endpointIn = %+v, %v", call, ok)
	}
	if d, ok := DependencyIn(line); !ok || d.Host != "api.example.com:443" {
		t.Errorf("DependencyIn = %+v, %v", d, ok)
	}
}

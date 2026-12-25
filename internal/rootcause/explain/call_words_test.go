package explain

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
)

// One failure in the words of many runtimes is one meaning.
func TestCallWordsReadEveryRuntimeAlike(t *testing.T) {
	cases := map[detection.Mode][]string{
		endpointRefused: {
			"dial tcp 10.0.0.1:5432: connect: connection refused",
			"Error: connect ECONNREFUSED 10.0.0.1:5432",
			"No connection could be made because the target machine " +
				"actively refused it.",
			"read ECONNRESET",
			"An existing connection was forcibly closed by the remote host",
		},
		endpointUnresolved: {
			"dial tcp: lookup db on 10.96.0.10:53: no such host",
			"getaddrinfo ENOTFOUND db",
			"java.net.UnknownHostException: db",
			"socket.gaierror: [Errno -2] Name or service not known",
			"curl: (6) Could not resolve host: db",
			"nodename nor servname provided, or not known",
		},
		endpointUnreachable: {
			"dial tcp 10.0.0.1:80: i/o timeout", "connect ETIMEDOUT",
			"connect EHOSTUNREACH 10.0.0.1:80", "No route to host",
			"Can't reach database server at db:5432",
		},
		endpointTLS: {
			"x509: certificate signed by unknown authority",
			"[SSL: CERTIFICATE_VERIFY_FAILED] certificate verify failed",
			"javax.net.ssl.SSLHandshakeException: PKIX path building failed",
			"Error: unable to verify the first certificate",
		},
	}
	for want, lines := range cases {
		for _, line := range lines {
			if got := endpointClass(strings.ToLower(line)); got != want {
				t.Errorf("%q reads as %q, want %q", line, got, want)
			}
		}
	}
}

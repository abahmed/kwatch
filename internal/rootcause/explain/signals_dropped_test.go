package explain

import "testing"

// A NetworkPolicy drops packets: what it leaves is a call that got no
// answer. A refusal, a reset, a TLS error or a name that does not exist
// came from a server that answered, and the kubelet's own probe comes
// from the node, which no policy cuts off.
func TestUnansweredSignalIsWhatADropLeaves(t *testing.T) {
	for _, text := range []string{
		"dial error (dial tcp 10.0.3.4:5432: i/o timeout)",
		"dial tcp 10.0.3.4:5432: connect: connection timed out",
		"java.net.SocketTimeoutException: connect timed out",
		"Error: connect ETIMEDOUT 10.0.3.4:6379",
		"dial tcp 10.0.3.4:5432: connect: no route to host",
		"lookup db on 10.96.0.10:53: read udp 10.244.0.5:39023->" +
			"10.96.0.10:53: i/o timeout",
		"Readiness probe failed: lookup db: i/o timeout",
		"getaddrinfo EAI_AGAIN db",
		"[Errno -3] Temporary failure in name resolution",
		"connection to server at \"10.0.3.4\", port 5432 failed: " +
			"timeout expired",
		"could not connect to server: timeout expired",
		"failed to connect to `host=db user=app`: dial error: " +
			"timeout: context deadline exceeded",
		"failed to connect to `host=db user=app`: dial error " +
			"(timeout: context deadline exceeded)",
	} {
		if !hasSignal(SignalUnanswered, text) {
			t.Errorf("%q must match", text)
		}
	}
	for _, text := range []string{
		"tls: failed to verify certificate: x509: certificate has " +
			"expired or is not yet valid",
		"dial tcp: lookup secrets.example.com on 10.96.0.10:53: " +
			"no such host",
		"connect to secrets.example.com:8443 failed: connection refused",
		"read tcp 10.0.0.5:4321->10.0.3.4:5432: connection reset by peer",
		"Timeout expired. The timeout period elapsed prior to " +
			"completion of the operation",
		"ERROR: query failed: context deadline exceeded",
		"session lookup failed: read tcp 10.0.0.5:4321->10.0.3.4:5432: " +
			"i/o timeout",
		"Readiness probe failed: Get \"http://10.244.0.9:8080/ready\": " +
			"dial tcp 10.244.0.9:8080: i/o timeout",
	} {
		if hasSignal(SignalUnanswered, text) {
			t.Errorf("%q must not match", text)
		}
	}
}

// An expired certificate is named by words about its dates; a
// certificate refused for its signer or its name is another fault.
func TestCertExpiredSignalNeedsDateWords(t *testing.T) {
	for _, text := range []string{
		"x509: certificate has expired or is not yet valid: current " +
			"time 2026-09-29T10:01:00Z is after 2026-09-28T10:00:00Z",
		"remote error: tls: expired certificate",
		"SSL routines:ssl3_read_bytes:sslv3 alert certificate expired",
		"java.security.cert.CertificateExpiredException: NotAfter: " +
			"Mon Sep 28 10:00:00 UTC 2026",
		"Error: certificate has expired (CERT_HAS_EXPIRED)",
		"invalid peer certificate: Expired",
	} {
		if !hasSignal(SignalCertExpired, text) {
			t.Errorf("%q must match", text)
		}
	}
	for _, text := range []string{
		"x509: certificate signed by unknown authority",
		"x509: certificate is valid for a.example, not b.example",
		"remote error: tls: handshake failure",
	} {
		if hasSignal(SignalCertExpired, text) {
			t.Errorf("%q must not match", text)
		}
	}
}

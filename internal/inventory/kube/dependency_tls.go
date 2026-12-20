package kube

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"syscall"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// What kwatch records of the TLS side of a dependency probe, beside the
// connect result. The handshake is the ClientHello and what the peer
// answers it, over the connection the probe already opened: no
// application bytes and no credentials are sent, and the connection
// closes at once. Everything read this way is read from kwatch's own
// pod, whose trust store and network path may differ from an app's.
const (
	// AttrTLSState is the result of the handshake: one of the TLS*
	// values below, or empty when no handshake was tried this round.
	AttrTLSState = "tls.state"
	// AttrLatencySlowMS is the connect time past which the probe calls
	// the dependency slow; absent when slow detection is off.
	AttrLatencySlowMS = "latency.slow.ms"

	// TLSOK: the peer's certificate verified for its name.
	TLSOK = "ok"
	// TLSUntrusted: the certificate chains to an authority kwatch does
	// not know. That says little about the peer: an app may carry a CA
	// that kwatch's pod does not.
	TLSUntrusted = "untrusted"
	// TLSHandshake: the peer refused or cut the handshake, so it may
	// not speak TLS on this port at all.
	TLSHandshake = "handshake"

	// FailureTLSExpired and FailureTLSHostname are certificate defects
	// of the peer that no trust store changes: it is not valid now, or
	// it is for another name. They fail the probe.
	FailureTLSExpired  = "tls-expired"
	FailureTLSHostname = "tls-hostname"
	// FailureNoRoute is a connect that found no path to the address.
	FailureNoRoute = "no-route"
)

// tlsPorts are the ports whose service speaks TLS from the first byte
// (HTTPS, SMTPS, LDAPS, IMAPS, POP3S, AMQPS, rediss and alternates).
// A port that starts in plain text (STARTTLS) is never handshaken: the
// ClientHello would be an application-protocol byte string to it.
var tlsPorts = map[string]bool{
	"443": true, "465": true, "636": true, "853": true, "993": true,
	"995": true, "5671": true, "6380": true, "8443": true,
}

// TLSPort reports whether a "host:port" endpoint is on a port that
// speaks TLS from the first byte.
func TLSPort(endpoint string) bool {
	_, port, err := net.SplitHostPort(endpoint)
	return err == nil && tlsPorts[port]
}

// secureDependency runs the handshake over conn when the probe is set
// to and the endpoint is on a TLS port, then closes conn. It returns
// the handshake's state ("" when none was tried) and the error that
// fails the probe, if the certificate is expired or for another name.
func (p *ActiveProber) secureDependency(
	ctx context.Context, conn net.Conn, endpoint string,
) (state string, err error) {
	defer func() { _ = conn.Close() }()
	if !p.cfg.DependencyTLS || !TLSPort(endpoint) {
		return "", nil
	}
	host, _, _ := net.SplitHostPort(endpoint)
	client := tls.Client(conn, p.tlsConfig(host))
	return tlsOutcome(client.HandshakeContext(ctx))
}

// tlsOutcome sorts a handshake error: a certificate that is not valid
// now or is for another name fails the probe, anything else is a state
// that only says what kwatch saw.
func tlsOutcome(err error) (string, error) {
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	var unknown x509.UnknownAuthorityError
	switch {
	case err == nil:
		return TLSOK, nil
	case errors.As(err, &invalid) && (invalid.Reason == x509.Expired):
		return "", err
	case errors.As(err, &hostname):
		return "", err
	case errors.As(err, &unknown):
		return TLSUntrusted, nil
	}
	return TLSHandshake, nil
}

// tlsFailureKind is the failure kind of a certificate defect, "" for
// any other error.
func tlsFailureKind(err error) string {
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	switch {
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return FailureTLSExpired
	case errors.As(err, &hostname):
		return FailureTLSHostname
	}
	return ""
}

// noRoute reports a connect that failed because no path leads to the
// address, which is not a refusal: nothing answered at all.
func noRoute(err error) bool {
	return errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.ENETUNREACH)
}

// stampDependencyLimits records the TLS state and the slow limit of a
// dependency probe on its observation. The state is always written
// when TLS probing is on, empty when no handshake ran, so a previous
// round's state never outlives the connect that stopped it.
func (p *ActiveProber) stampDependencyLimits(
	observation *inventory.Observation, state string,
) {
	if p.cfg.DependencyTLS {
		observation.Attributes[AttrTLSState] = inventory.Text(state)
	}
	if p.slowDetection() {
		observation.Attributes[AttrLatencySlowMS] = inventory.Number(
			float64(p.cfg.SlowConnect / time.Millisecond))
	}
}

// slowDetection reports whether the slow limit can be told apart from a
// timeout: a limit at or above the probe timeout is never reached (the
// connect fails first), so detection is off, as it is for a limit of
// zero. This keeps the one-second default valid beside a short timeout.
func (p *ActiveProber) slowDetection() bool {
	return p.cfg.SlowConnect > 0 &&
		(p.cfg.Timeout <= 0 || p.cfg.SlowConnect < p.cfg.Timeout)
}

package kube_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// peer is a TLS server on loopback with a certificate a test shapes.
type peer struct {
	addr  string
	roots *x509.CertPool
}

// certOptions shape the certificate a test peer presents.
type certOptions struct {
	names []string
	// notAfter, when set, ends the validity.
	notAfter time.Time
}

// startPeer serves TLS with a certificate for opts, signed by a CA the
// returned peer's roots hold.
func startPeer(t *testing.T, opts certOptions) *peer {
	t.Helper()
	now := fixedTime()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true,
		Subject:   pkix.Name{CommonName: "test ca"},
		NotBefore: now.Add(-48 * time.Hour), NotAfter: now.Add(48 * time.Hour),
		KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate,
		&caKey.PublicKey, caKey)
	require.NoError(t, err)
	ca, err := x509.ParseCertificate(caDER)
	require.NoError(t, err)
	notAfter := opts.notAfter
	if notAfter.IsZero() {
		notAfter = now.Add(24 * time.Hour)
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2), DNSNames: opts.names,
		NotBefore: now.Add(-47 * time.Hour), NotAfter: notAfter,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca,
		&leafKey.PublicKey, caKey)
	require.NoError(t, err)
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{{
			Certificate: [][]byte{leafDER}, PrivateKey: leafKey}},
		Time: fixedTime,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				_ = conn.(*tls.Conn).Handshake()
				_ = conn.Close()
			}()
		}
	}()
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	return &peer{addr: listener.Addr().String(), roots: roots}
}

// dialPeer dials addr whatever address the probe asks for.
func dialPeer(addr string) func(
	context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
}

// probeTLS probes one dependency on a TLS port against a peer.
func probeTLS(
	t *testing.T, name string, cfg kube.ActiveProbeConfig, addr string,
) inventory.Observation {
	t.Helper()
	cfg.AutoDependencies = true
	cfg.Model = podCalling(t, name)
	cfg.Dial = dialPeer(addr)
	id := inventory.CoreID(kube.KindExternalEndpoint, "", name)
	return runActive(t, cfg)[id]
}

func TestDependencyTLSVerifiedCertificateIsRecorded(t *testing.T) {
	p := startPeer(t, certOptions{names: []string{"api.example.com"}})

	o := probeTLS(t, "api.example.com:443", kube.ActiveProbeConfig{
		DependencyTLS: true, TLSRoots: p.roots,
		SlowConnect: time.Second}, p.addr)

	healthy, _ := o.Attributes[kube.AttrHealthy].AsBool()
	assert.True(t, healthy)
	assert.Equal(t, kube.TLSOK, o.Attributes[kube.AttrTLSState].AsText())
	slow, _ := o.Attributes[kube.AttrLatencySlowMS].AsNumber()
	assert.Equal(t, 1000.0, slow, "the slow limit travels with the result")
}

func TestDependencyTLSExpiredCertificateFailsTheProbe(t *testing.T) {
	p := startPeer(t, certOptions{names: []string{"api.example.com"},
		notAfter: fixedTime().Add(-time.Hour)})

	o := probeTLS(t, "api.example.com:443", kube.ActiveProbeConfig{
		DependencyTLS: true, TLSRoots: p.roots}, p.addr)

	healthy, _ := o.Attributes[kube.AttrHealthy].AsBool()
	assert.False(t, healthy)
	assert.Equal(t, kube.FailureTLSExpired,
		o.Attributes[kube.AttrProbeFailureKind].AsText())
}

func TestDependencyTLSWrongNameFailsTheProbe(t *testing.T) {
	p := startPeer(t, certOptions{names: []string{"other.example.com"}})

	o := probeTLS(t, "api.example.com:443", kube.ActiveProbeConfig{
		DependencyTLS: true, TLSRoots: p.roots}, p.addr)

	healthy, _ := o.Attributes[kube.AttrHealthy].AsBool()
	assert.False(t, healthy)
	assert.Equal(t, kube.FailureTLSHostname,
		o.Attributes[kube.AttrProbeFailureKind].AsText())
}

func TestDependencyTLSUnknownAuthorityOnlySaysWhatKwatchSaw(t *testing.T) {
	p := startPeer(t, certOptions{names: []string{"api.example.com"}})

	// The peer's CA is not in kwatch's trust store (the default one).
	o := probeTLS(t, "api.example.com:443", kube.ActiveProbeConfig{
		DependencyTLS: true, TLSRoots: x509.NewCertPool()}, p.addr)

	healthy, _ := o.Attributes[kube.AttrHealthy].AsBool()
	assert.True(t, healthy, "kwatch's trust store may differ from the app's")
	assert.Equal(t, kube.TLSUntrusted,
		o.Attributes[kube.AttrTLSState].AsText())
}

func TestDependencyTLSPeerThatDoesNotSpeakTLSIsAState(t *testing.T) {
	plain, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = plain.Close() })
	go func() {
		conn, err := plain.Accept()
		if err == nil {
			_, _ = conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			_ = conn.Close()
		}
	}()

	o := probeTLS(t, "api.example.com:443", kube.ActiveProbeConfig{
		DependencyTLS: true}, plain.Addr().String())

	healthy, _ := o.Attributes[kube.AttrHealthy].AsBool()
	assert.True(t, healthy)
	assert.Equal(t, kube.TLSHandshake,
		o.Attributes[kube.AttrTLSState].AsText())
}

func TestDependencyTLSIsOffUnlessAskedFor(t *testing.T) {
	p := startPeer(t, certOptions{names: []string{"other.example.com"}})

	o := probeTLS(t, "api.example.com:443", kube.ActiveProbeConfig{
		TLSRoots: p.roots}, p.addr)

	healthy, _ := o.Attributes[kube.AttrHealthy].AsBool()
	assert.True(t, healthy, "a plain connect is all that was asked")
	assert.NotContains(t, o.Attributes, kube.AttrTLSState)
	assert.NotContains(t, o.Attributes, kube.AttrLatencySlowMS)
}

func TestDependencyTLSSendsNothingToAPlainTextPort(t *testing.T) {
	plain, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = plain.Close() })
	read := make(chan []byte, 1)
	go func() {
		conn, err := plain.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		data, _ := io.ReadAll(conn)
		read <- data
	}()

	o := probeTLS(t, "db.example.com:5432", kube.ActiveProbeConfig{
		DependencyTLS: true}, plain.Addr().String())

	assert.Empty(t, <-read, "a database port gets a connect and no bytes")
	assert.Equal(t, "", o.Attributes[kube.AttrTLSState].AsText())
}

func TestDependencyTLSSendsOnlyAClientHello(t *testing.T) {
	spy, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = spy.Close() })
	read := make(chan []byte, 1)
	go func() {
		conn, err := spy.Accept()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		buf := make([]byte, 4096)
		n, _ := conn.Read(buf)
		read <- buf[:n]
		_ = conn.Close()
	}()

	probeTLS(t, "api.example.com:443", kube.ActiveProbeConfig{
		DependencyTLS: true}, spy.Addr().String())

	first := <-read
	require.NotEmpty(t, first)
	assert.Equal(t, byte(22), first[0], "a TLS handshake record")
	assert.Equal(t, byte(1), first[5], "a ClientHello")
}

func TestDependencyProbeNoRouteIsItsOwnKind(t *testing.T) {
	noRoute := &net.OpError{Op: "dial", Err: os.NewSyscallError("connect",
		syscall.EHOSTUNREACH)}
	model := podCalling(t, "db.example.com:5432")
	id := inventory.CoreID(kube.KindExternalEndpoint, "", "db.example.com:5432")

	o := runActive(t, kube.ActiveProbeConfig{AutoDependencies: true,
		Model: model, Dial: failWith(noRoute)})[id]

	assert.Equal(t, kube.FailureNoRoute,
		o.Attributes[kube.AttrProbeFailureKind].AsText())
}

func TestDependencyTLSIPHostChecksChainNotName(t *testing.T) {
	p := startPeer(t, certOptions{names: []string{"api.example.com"}})

	o := probeTLS(t, "10.1.2.3:443", kube.ActiveProbeConfig{
		DependencyTLS: true, TLSRoots: p.roots}, p.addr)

	healthy, _ := o.Attributes[kube.AttrHealthy].AsBool()
	assert.True(t, healthy, "a DNS-only certificate fails no IP caller")
	assert.Equal(t, kube.TLSOK, o.Attributes[kube.AttrTLSState].AsText())

	expired := startPeer(t, certOptions{names: []string{"x.example.com"},
		notAfter: fixedTime().Add(-time.Hour)})
	o = probeTLS(t, "10.1.2.3:443", kube.ActiveProbeConfig{
		DependencyTLS: true, TLSRoots: expired.roots}, expired.addr)
	assert.Equal(t, kube.FailureTLSExpired,
		o.Attributes[kube.AttrProbeFailureKind].AsText())
}

func TestDependencySlowLimitAtTheTimeoutIsOff(t *testing.T) {
	p := startPeer(t, certOptions{names: []string{"api.example.com"}})

	o := probeTLS(t, "api.example.com:443", kube.ActiveProbeConfig{
		DependencyTLS: true, TLSRoots: p.roots,
		SlowConnect: time.Second, Timeout: time.Second}, p.addr)

	_, set := o.Attributes[kube.AttrLatencySlowMS]
	assert.False(t, set, "a limit the timeout cuts short is never reached")
}

package replica

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/abahmed/kwatch/internal/clock"
)

// serverName is the one name in every replica's certificate. Both sides
// check it: a pod's address changes and proves nothing.
const serverName = "replica.kwatch.internal"

const (
	caLifetime = 10 * 365 * 24 * time.Hour
	// clockSkew is how far apart the clocks of two nodes may be.
	clockSkew = 24 * time.Hour
)

// ErrCA means the stored CA cannot be used.
var ErrCA = errors.New("replica: CA not usable")

// NewCA makes a private CA, as one PEM block with its key. Whoever holds
// it is a kwatch replica.
func NewCA(now time.Time) ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("replica: CA key: %w", err)
	}
	template := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "kwatch replicas"},
		NotBefore:             now.Add(-clockSkew),
		NotAfter:              now.Add(caLifetime),
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true, IsCA: true, MaxPathLenZero: true,
	}
	der, err := sign(template, template, key, key)
	if err != nil {
		return nil, err
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("replica: encode CA key: %w", err)
	}
	out := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return append(out, pem.EncodeToMemory(&pem.Block{
		Type: "PRIVATE KEY", Bytes: raw})...), nil
}

func sign(
	template, parent *x509.Certificate, public, signer *ecdsa.PrivateKey,
) ([]byte, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, fmt.Errorf("replica: serial: %w", err)
	}
	template.SerialNumber = serial
	der, err := x509.CreateCertificate(rand.Reader, template, parent,
		&public.PublicKey, signer)
	if err != nil {
		return nil, fmt.Errorf("replica: sign: %w", err)
	}
	return der, nil
}

// Identity is what one pod proves itself with. Its key is never stored.
type Identity struct {
	cert  tls.Certificate
	pool  *x509.CertPool
	clock clock.Clock
}

// NewIdentity issues a certificate from the CA that NewCA made.
func NewIdentity(ca []byte, c clock.Clock) (*Identity, error) {
	c = clock.Require(c)
	pair, err := tls.X509KeyPair(ca, ca)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCA, err)
	}
	signer, ok := pair.PrivateKey.(*ecdsa.PrivateKey)
	if !ok || !pair.Leaf.IsCA {
		return nil, fmt.Errorf("%w: not a kwatch CA", ErrCA)
	}
	if !c.Now().Before(pair.Leaf.NotAfter) {
		return nil, fmt.Errorf("%w: expired", ErrCA)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("replica: key: %w", err)
	}
	der, err := sign(&x509.Certificate{
		Subject:   pkix.Name{CommonName: serverName},
		DNSNames:  []string{serverName},
		NotBefore: pair.Leaf.NotBefore,
		NotAfter:  pair.Leaf.NotAfter,
		KeyUsage:  x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth,
			x509.ExtKeyUsageClientAuth},
	}, pair.Leaf, key, signer)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(pair.Leaf)
	return &Identity{pool: pool, clock: c, cert: tls.Certificate{
		Certificate: [][]byte{der}, PrivateKey: key}}, nil
}

func (i *Identity) config(protocols ...string) *tls.Config {
	return &tls.Config{
		NextProtos:   protocols,
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{i.cert},
		RootCAs:      i.pool,
		ServerName:   serverName,
		ClientCAs:    i.pool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
	}
}

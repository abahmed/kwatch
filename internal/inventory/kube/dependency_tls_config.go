package kube

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
)

var errNoPeerCertificate = errors.New("tls: no peer certificate")

// tlsConfig is the handshake setup for host. A host given as an IP
// address has its chain and validity checked but not its name: a
// certificate made for DNS names says nothing about an address, and
// callers that connect by address do not check one either.
func (p *ActiveProber) tlsConfig(host string) *tls.Config {
	cfg := &tls.Config{
		ServerName: host, MinVersion: tls.VersionTLS12,
		RootCAs: p.cfg.TLSRoots, Time: p.cfg.Now,
	}
	if net.ParseIP(host) == nil {
		return cfg
	}
	cfg.InsecureSkipVerify = true // the chain is verified below
	cfg.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 {
			return errNoPeerCertificate
		}
		opts := x509.VerifyOptions{
			Roots:         p.cfg.TLSRoots,
			Intermediates: x509.NewCertPool(),
		}
		if p.cfg.Now != nil {
			opts.CurrentTime = p.cfg.Now()
		}
		for _, c := range state.PeerCertificates[1:] {
			opts.Intermediates.AddCert(c)
		}
		_, err := state.PeerCertificates[0].Verify(opts)
		return err
	}
	return cfg
}

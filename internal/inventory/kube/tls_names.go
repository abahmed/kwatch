package kube

import (
	"crypto/x509"
	"encoding/pem"
	"slices"
	"strings"

	networkingv1 "k8s.io/api/networking/v1"
)

const (
	// AttrCertNames lists the host names a Secret's TLS certificate is
	// for, sorted and separated by commas.
	AttrCertNames = "tls.names"
	// AttrIngressTLSHosts lists the hosts an Ingress serves with each TLS
	// Secret, "secret=host,host" separated by semicolons.
	AttrIngressTLSHosts = "ingress.tls.hosts"
)

// certNamesAnnotation carries AttrCertNames on the cached Secret, whose
// certificate is replaced by a digest.
const certNamesAnnotation = "kwatch.dev/tls-names"

// maxCertNames bounds the names kept: a certificate for more is not
// judged.
const maxCertNames = 100

// certificateNames are the host names of the first certificate in data,
// or "" when it has none or too many. Clients ignore the common name, so
// it is not read.
func certificateNames(data []byte) string {
	block, _ := pem.Decode(data)
	if block == nil {
		return ""
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || len(cert.DNSNames) > maxCertNames {
		return ""
	}
	names := make([]string, 0, len(cert.DNSNames))
	for _, name := range cert.DNSNames {
		names = append(names, strings.ToLower(name))
	}
	slices.Sort(names)
	return strings.Join(names, ",")
}

// ingressTLSHosts is AttrIngressTLSHosts of ing.
func ingressTLSHosts(ing *networkingv1.Ingress) string {
	var out []string
	for _, tls := range ing.Spec.TLS {
		if tls.SecretName != "" && len(tls.Hosts) > 0 {
			out = append(out, tls.SecretName+"="+
				strings.Join(tls.Hosts, ","))
		}
	}
	return strings.Join(out, ";")
}

// CertCovers reports whether a certificate for names (AttrCertNames)
// is valid for host. A wildcard stands for exactly one label.
func CertCovers(names, host string) bool {
	host = strings.ToLower(host)
	_, parent, _ := strings.Cut(host, ".")
	for name := range strings.SplitSeq(names, ",") {
		if name == host || parent != "" && name == "*."+parent {
			return true
		}
	}
	return false
}

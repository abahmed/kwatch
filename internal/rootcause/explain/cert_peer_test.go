package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const peerCertText = `Error: Post "https://api.partner.example:443/v2/` +
	`charge": x509: certificate has expired or is not yet valid`

var partnerEndpoint = inventory.CoreID(kube.KindExternalEndpoint, "",
	"api.partner.example:443")

// An expired certificate in a Secret the pods mount is not blamed for a
// failed call whose endpoint kwatch's own probe finds failing: the
// words describe the peer's certificate.
func TestPeerCertificateIsNotOurMountedSecret(t *testing.T) {
	f := newFixture(t)
	effect := certCase(f, "Cert.Expired", peerCertText)
	f.observe(partnerEndpoint, map[string]inventory.Value{
		kube.AttrHealthy: inventory.Bool(false)})

	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Root.Kind == kube.KindSecret {
		t.Fatalf("our mounted Secret blamed for the peer: %v", c.Root)
	}
}

// With no probe answer about the peer, the Secret stays the cause.
func TestUnprobedPeerCertificateKeepsTheSecret(t *testing.T) {
	f := newFixture(t)
	effect := certCase(f, "Cert.Expired", peerCertText)

	requireCause(t, f.explain(), effect, "secret/shop/api-tls")
}

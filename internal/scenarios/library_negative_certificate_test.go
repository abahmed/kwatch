package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// negativeCertificateScenarios hold look-alikes of an expired certificate.
func negativeCertificateScenarios() []scenario {
	return []scenario{negCertificatePeerExpired()}
}

const negPeer = "api.partner.example:443"

// negCertificatePeerExpired: the service-b pods mount a client TLS
// certificate that expired a day ago, long after the partner stopped
// requiring it, and crash verifying the partner's own certificate, which
// the error says has expired. The expired thing is the partner's, which
// kwatch probes and finds refusing; the mounted Secret is not why.
func negCertificatePeerExpired() scenario {
	return scenario{
		expect: expectation{
			Name: "certificate-peer-expired-not-our-mounted-secret",
			Description: "Pods mounting an expired client certificate " +
				"crash on the partner's expired server certificate.",
			Root: "external-endpoint//" + negPeer, Tier: "notify",
			MaxMessages: 3,
			// The expired mounted Secret is a true, separate finding
			// (told first, with no cause); it is not the crash's cause.
			Unrelated: []string{"secret/shop/bank-client-tls"},
			MustNotBlame: []string{"secret/shop/bank-client-tls",
				"deployment/shop/service-b", "node//n1"},
		},
		build: buildNegCertificatePeer,
	}
}

func buildNegCertificatePeer(c *cluster) {
	w := certificatePool(c, c.start.Add(-24*time.Hour))
	peer := inventory.CoreID(kube.KindExternalEndpoint, "", negPeer)
	c.after(time.Minute)
	message := "Error: Post https://api.partner.example:443/v2/charge: " +
		"x509: certificate has expired or is not yet valid: current " +
		"time " + c.now.UTC().Format(time.RFC3339) + " is after " +
		"2026-09-29T08:00:00Z"
	for restarts := int32(1); restarts <= 5; restarts++ {
		c.probe(peer, "x509: certificate has expired or is not yet valid")
		c.update(w.pod(0, "n1", crashLoop(1, "Error", message, restarts)),
			w.pod(1, "n1", crashLoop(1, "Error", message, restarts)))
		w.setReady(0)
		c.update(w.objects())
		c.after(45 * time.Second)
	}
}

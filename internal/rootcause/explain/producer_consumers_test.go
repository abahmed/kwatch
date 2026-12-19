package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const rateLimitedText = "Error creating new order :: too many " +
	"certificates (5) already issued for this exact set of identifiers"

var (
	tlsSecret = inventory.CoreID(kube.KindSecret, "shop", "shop-tls")
	tlsMaker  = inventory.NewEntityID("cert-manager.io", "certificate",
		"shop", "shop-tls-1")
)

// ingressTLSCase is an Ingress whose TLS Secret does not exist, next to
// the Certificate that should make it. The Certificate references an
// Issuer kwatch never saw and fails with message.
func ingressTLSCase(f *fixture, message string) inventory.EntityID {
	issuer := inventory.NewEntityID("cert-manager.io", "issuer", "shop",
		"letsencrypt")
	f.add(tlsMaker)
	f.relate(tlsMaker, inventory.Produces, tlsSecret)
	f.relate(tlsMaker, inventory.References, tlsSecret, issuer)
	f.fail(tlsMaker, detection.ModeCondition, failingH, 1, message)
	ingress := inventory.CoreID(kube.KindIngress, "shop", "shop")
	f.add(ingress)
	f.relate(ingress, inventory.References, tlsSecret)
	f.fail(ingress, detection.ModeIngressTLSSecretMissing, failingH, 5,
		"Ingress TLS Secret shop-tls does not exist")
	return ingress
}

// An Ingress waits for its TLS Secret as a pod would: the Certificate
// that reports why it cannot make it is the cause, though its Issuer was
// never seen, since its own condition gives a reason of its own.
func TestProducerExplainsAnyConsumer(t *testing.T) {
	f := newFixture(t)
	effect := ingressTLSCase(f, rateLimitedText)
	c, ok := f.explain().CauseOf(effect)
	if !ok || c.Root != tlsMaker || c.Row != RuleProducerFailing {
		t.Fatalf("cause = %+v, want %s by %s", c, tlsMaker,
			RuleProducerFailing)
	}
}

// A maker's failure counts against a missing dependency only when its
// message speaks of neither the missing object nor what it makes: one
// that names them, or says nothing, may fail for want of the dependency.
func TestProducerOwnReasonOutweighsMissingDependency(t *testing.T) {
	cases := map[string]struct {
		message string
		want    bool
	}{
		"own reason":           {rateLimitedText, true},
		"names the dependency": {`"letsencrypt" not found`, false},
		"names its kind":       {"referenced issuer is not ready", false},
		"names what it makes":  {"Issuing as Secret does not exist", false},
		"no message":           {"", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			ingressTLSCase(f, tc.message)
			got := newView(f.snapshot()).producerFailing(tlsSecret)
			if got != tc.want {
				t.Fatalf("producerFailing = %v, want %v", got, tc.want)
			}
		})
	}
}

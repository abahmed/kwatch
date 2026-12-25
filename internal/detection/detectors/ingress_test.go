package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestIngressReportsMissingTLSSecret(t *testing.T) {
	m := newTestModel()
	ing := newID(kube.KindIngress, "ns", "service-a")
	put(m, ing, t0, nil)
	link(m, ing, inventory.References,
		inventory.CoreID(kube.KindSecret, "ns", "service-a-tls"))

	// A certificate controller creates the Secret after the Ingress.
	early := evaluate(Ingress{}, m, t0.Add(DefaultTLSSecretGrace-time.Second),
		ing, nil)
	assert.Empty(t, early.Findings)
	assert.Equal(t, time.Second, early.RecheckAfter)

	eval := evaluate(Ingress{}, m, t0.Add(DefaultTLSSecretGrace), ing, nil)

	require.Len(t, eval.Findings, 1)
	assert.Equal(t, "Ingress.TLSSecretMissing", string(eval.Findings[0].Mode))
	assert.Contains(t, eval.Findings[0].Summary, "service-a-tls")

	put(m, inventory.CoreID(kube.KindSecret, "ns", "service-a-tls"), t0, nil)
	assert.Empty(t, evaluate(Ingress{}, m, t0.Add(time.Hour), ing,
		nil).Findings)
}

func TestIngressReportsMissingClass(t *testing.T) {
	m := newTestModel()
	ing := newID(kube.KindIngress, "ns", "service-a")
	put(m, ing, t0, map[string]inventory.Value{
		kube.AttrIngressClass: inventory.Text("nginx"),
	})

	assert.Empty(t, evaluate(Ingress{}, m, t0, ing, nil).Findings,
		"a class absent for a moment may be on its way")
	eval := evaluateAfterGrace(Ingress{}, m, t0, DefaultClassGrace, ing,
		nil)

	require.Len(t, eval.Findings, 1)
	assert.Equal(t, "Ingress.ClassMissing", string(eval.Findings[0].Mode))

	unsynced := func(kind inventory.Kind) bool {
		return kind != kube.KindIngressClass
	}
	assert.Empty(t, evaluate(Ingress{}, m, t0, ing, unsynced).Findings)

	put(m, inventory.CoreID(kube.KindIngressClass, "", "nginx"), t0, nil)
	assert.Empty(t, evaluate(Ingress{}, m, t0, ing, nil).Findings)
}

func TestIngressWithoutClassNameIsNotJudged(t *testing.T) {
	m := newTestModel()
	ing := newID(kube.KindIngress, "ns", "service-a")
	put(m, ing, t0, nil)

	assert.Empty(t, evaluate(Ingress{}, m, t0, ing, nil).Findings)
}

func TestIngressReportsACertificateForAnotherHost(t *testing.T) {
	m := newTestModel()
	ing := newID(kube.KindIngress, "ns", "shop")
	secret := inventory.CoreID(kube.KindSecret, "ns", "site-tls")
	put(m, ing, t0, map[string]inventory.Value{
		kube.AttrIngressTLSHosts: inventory.Text(
			"site-tls=shop.example.test"),
	})
	put(m, secret, t0, map[string]inventory.Value{
		kube.AttrCertNames: inventory.Text("old.example.test"),
	})
	link(m, ing, inventory.References, secret)

	eval := evaluate(Ingress{}, m, t0.Add(DefaultTLSSecretGrace), ing, nil)

	require.Len(t, eval.Findings, 1)
	assert.Equal(t, "Ingress serves shop.example.test with the certificate "+
		"of Secret site-tls, which is for old.example.test",
		eval.Findings[0].Summary)

	put(m, secret, t0, map[string]inventory.Value{
		kube.AttrCertNames: inventory.Text("*.example.test"),
	})
	assert.Empty(t, evaluate(Ingress{}, m, t0.Add(time.Hour), ing,
		nil).Findings)
}

package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// expiringSecret puts a TLS Secret that ends in days, used by a pod,
// and returns its id. certificate is the cert-manager Certificate that
// writes it ("" when none does).
func expiringSecret(
	m *inventory.Model, days int, certificate string,
) inventory.EntityID {
	secret := newID(kube.KindSecret, "shop", "api-tls")
	attrs := map[string]inventory.Value{kube.AttrCertExpiry: inventory.Time(
		t0.Add(time.Duration(days) * 24 * time.Hour))}
	if certificate != "" {
		attrs[kube.AttrCertificateName] = inventory.Text(certificate)
	}
	put(m, secret, t0, attrs)
	pod := newID(kube.KindPod, "shop", "api")
	put(m, pod, t0, nil)
	link(m, pod, inventory.References, secret)
	return secret
}

func certificateObject(
	m *inventory.Model, ready string, issuingSince time.Time,
) {
	id := inventory.NewEntityID(certManagerGroup, kindCertificate,
		"shop", "api")
	put(m, id, t0, nil)
	setCondition(m, id, "Ready", ready, "", "", t0)
	if !issuingSince.IsZero() {
		setCondition(m, id, "Issuing", "True", "", "", issuingSince)
	}
}

func detectExpiring(
	m *inventory.Model, id inventory.EntityID, c Certificate,
) []detection.Finding {
	return c.Detect(testDetectorContext(m, t0), entityOf(m, id))
}

func TestCertificateExpiringUnmanagedIsALowFinding(t *testing.T) {
	m := newTestModel()
	id := expiringSecret(m, 12, "")

	found := detectExpiring(m, id, Certificate{})

	require.Len(t, found, 1)
	assert.Equal(t, reasons.TLSCertExpiring, found[0].Reason)
	assert.Equal(t, detection.Info, found[0].Severity)
	assert.Equal(t, "Has a certificate that expires on 2024-01-13 "+
		"(12 days) and nothing renews it", found[0].Summary)
}

// In its last days it can no longer wait for the digest.
func TestCertificateExpiringSoonIsAWarning(t *testing.T) {
	for days, want := range map[int]detection.Severity{
		4: detection.Info, 3: detection.Warning, 1: detection.Warning,
	} {
		m := newTestModel()
		id := expiringSecret(m, days, "")

		found := detectExpiring(m, id, Certificate{})

		require.Len(t, found, 1)
		assert.Equal(t, want, found[0].Severity, "%d days", days)
	}
}

func TestCertificateExpiringOutsideTheWindowIsNoFinding(t *testing.T) {
	m := newTestModel()
	id := expiringSecret(m, 15, "")

	assert.Empty(t, detectExpiring(m, id, Certificate{}))
	assert.Empty(t, detectExpiring(m, id,
		Certificate{Window: 10 * 24 * time.Hour}))
}

func TestCertificateExpiringWindowIsConfigurable(t *testing.T) {
	m := newTestModel()
	id := expiringSecret(m, 20, "")

	assert.Len(t, detectExpiring(m, id,
		Certificate{Window: 30 * 24 * time.Hour}), 1)
}

func TestCertificateExpiringCanBeTurnedOff(t *testing.T) {
	m := newTestModel()
	id := expiringSecret(m, 3, "")

	assert.Empty(t, detectExpiring(m, id, Certificate{Window: -1}))
}

func TestCertificateExpiringUnusedSecretIsNoFinding(t *testing.T) {
	m := newTestModel()
	id := newID(kube.KindSecret, "shop", "old-tls")
	put(m, id, t0, map[string]inventory.Value{
		kube.AttrCertExpiry: inventory.Time(t0.Add(48 * time.Hour))})

	assert.Empty(t, detectExpiring(m, id, Certificate{}))
}

func TestCertificateExpiringRenewedByCertManagerIsNoFinding(t *testing.T) {
	m := newTestModel()
	id := expiringSecret(m, 5, "shop/api")
	certificateObject(m, "True", time.Time{})

	assert.Empty(t, detectExpiring(m, id, Certificate{}))
}

func TestCertificateExpiringNotReadyCertificateIsAFinding(t *testing.T) {
	m := newTestModel()
	id := expiringSecret(m, 5, "shop/api")
	certificateObject(m, "False", time.Time{})

	found := detectExpiring(m, id, Certificate{})

	require.Len(t, found, 1)
	assert.Contains(t, found[0].Summary,
		"and cert-manager Certificate shop/api is not Ready")
}

func TestCertificateExpiringRenewalStuckIsAFinding(t *testing.T) {
	m := newTestModel()
	id := expiringSecret(m, 5, "shop/api")
	certificateObject(m, "True", t0.Add(-3*time.Hour))

	found := detectExpiring(m, id, Certificate{})

	require.Len(t, found, 1)
	assert.Contains(t, found[0].Summary, "has been renewing since")
}

func TestCertificateExpiringMissingCertificateIsAFinding(t *testing.T) {
	m := newTestModel()
	id := expiringSecret(m, 5, "shop/api")

	found := detectExpiring(m, id, Certificate{})

	require.Len(t, found, 1)
	assert.Contains(t, found[0].Summary,
		"its cert-manager Certificate shop/api does not exist")
}

func TestCertificateExpiringHoldsWhenCertificatesAreNotSynced(t *testing.T) {
	m := newTestModel()
	id := expiringSecret(m, 5, "shop/api")

	ev := evaluate(Certificate{}, m, t0, id, func(k inventory.Kind) bool {
		return k != kindCertificate
	})

	assert.Empty(t, ev.Findings)
}

func TestCertificateExpiringAsksToLookWhenTheWindowOpens(t *testing.T) {
	m := newTestModel()
	id := expiringSecret(m, 20, "")

	ev := evaluate(Certificate{}, m, t0, id, nil)

	assert.Equal(t, 6*24*time.Hour, ev.RecheckAfter)
}

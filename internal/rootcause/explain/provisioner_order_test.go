package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// scaledProvisioner is a claim failing from minute 2 and its driver's
// controller, scaled to zero at minute scaledAt.
func scaledProvisioner(f *fixture, scaledAt int) inventory.EntityID {
	claim := provisionerClaim(f, "ebs.csi.example.com")
	f.workload("kube-system", "ebs-csi-controller", 2)
	driver := inventory.CoreID(kube.KindDeployment, "kube-system",
		"ebs-csi-controller")
	f.attrs(driver, map[string]inventory.Value{
		kube.AttrReadyReplicas: inventory.Number(0)})
	f.change(driver, scaledAt, "spec.replicas")
	return claim
}

// A controller scaled down after the claim began to fail did not cause
// the claim's first failures: the driver was up and answered them.
func TestProvisionerScaledDownAfterTheClaimIsNotBlamed(t *testing.T) {
	f := newFixture(t)
	claim := scaledProvisioner(f, 8)

	if c, ok := f.explain().CauseOf(claim); ok &&
		c.Row == "provisioner-down" {
		t.Fatalf("blamed a controller scaled down later: %v", c.Root)
	}
}

// Scaled down before the claim began to fail, it is the cause.
func TestProvisionerScaledDownBeforeTheClaimIsBlamed(t *testing.T) {
	f := newFixture(t)
	claim := scaledProvisioner(f, 1)

	requireCause(t, f.explain(), claim,
		"deployment/kube-system/ebs-csi-controller")
}

// crashingProvisioner is a claim failing from minute 2 and its driver's
// controller, whose pod and container crash from minute crashAt while
// the deployment shows no ready replica.
func crashingProvisioner(f *fixture, crashAt int) inventory.EntityID {
	claim := provisionerClaim(f, "ebs.csi.example.com")
	pods := f.workload("kube-system", "ebs-csi-controller", 1)
	driver := inventory.CoreID(kube.KindDeployment, "kube-system",
		"ebs-csi-controller")
	f.attrs(driver, map[string]inventory.Value{
		kube.AttrReadyReplicas: inventory.Number(0)})
	f.fail(containerOf(pods[0]), detection.ModeCrashLoop, degradedH,
		crashAt, "")
	f.fail(pods[0], detection.ModeCrashLoop, degradedH, crashAt, "")
	return claim
}

// A controller that starts to crash-loop after the claim began to fail
// did not cause the first failures: the driver was up and refused them.
func TestProvisionerCrashingAfterTheClaimIsNotBlamed(t *testing.T) {
	f := newFixture(t)
	claim := crashingProvisioner(f, 8)

	if c, ok := f.explain().CauseOf(claim); ok &&
		c.Row == "provisioner-down" {
		t.Fatalf("blamed a controller that crashed later: %v", c.Root)
	}
}

// Crashing before the claim began to fail, it is the cause.
func TestProvisionerCrashingBeforeTheClaimIsBlamed(t *testing.T) {
	f := newFixture(t)
	claim := crashingProvisioner(f, 1)

	requireCause(t, f.explain(), claim,
		"deployment/kube-system/ebs-csi-controller")
}

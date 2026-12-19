package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// An operator that provisions a cloud resource says Ready=False for as
// long as the provider takes: that is work, not a failure, until it has
// lasted the provisioning window.
func TestCustomReadyFalseAtWorkWaitsTheProvisioningWindow(t *testing.T) {
	for _, reason := range []string{"Reconciling", "Updating", "Deleting"} {
		t.Run(reason, func(t *testing.T) {
			m, id := customResource("account", true)
			setCondition(m, id, "Ready", "False", reason, "in progress", t0)

			early := evaluate(Custom{}, m, t0.Add(
				DefaultProvisioningGrace-1), id, nil)
			late := evaluate(Custom{}, m, t0.Add(
				DefaultProvisioningGrace), id, nil)

			assert.Empty(t, early.Findings)
			assert.NotZero(t, early.RecheckAfter)
			require.Len(t, late.Findings, 1)
			assert.Contains(t, late.Findings[0].Summary, reason)
		})
	}
}

func TestCustomReadyFalseThatIsNotWorkKeepsTheShortWindow(t *testing.T) {
	tests := []struct {
		name, condition, reason string
	}{
		{"a failed update", "Ready", "UpdateFailed"},
		{"a failed delete", "Ready", "DeleteFailed"},
		{"a missing dependency", "Ready", "DependencyNotFound"},
		{"no reason", "Ready", ""},
		{"work of another condition", "Synced", "Reconciling"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, id := customResource("account", true)
			setCondition(m, id, tt.condition, "False", tt.reason, "boom", t0)

			got := evaluate(Custom{}, m, t0.Add(DefaultCustomFailing), id,
				nil).Findings

			assert.Len(t, got, 1)
		})
	}
}

// Work in progress does not hide a failure beside it.
func TestCustomWorkBesideAFailureUsesTheShortWindow(t *testing.T) {
	m, id := customResource("account", true)
	setCondition(m, id, "Ready", "False", "Reconciling", "working", t0)
	setCondition(m, id, "Failed", "True", "Boom", "it broke", t0)

	got := evaluate(Custom{}, m, t0.Add(DefaultCustomFailing), id,
		nil).Findings

	require.Len(t, got, 1)
	assert.Contains(t, got[0].Summary, "Failed=True")
}

// managedAccount is an account object whose controller Deployment, as
// its field manager names it, has available replicas.
func managedAccount(
	t *testing.T, available float64,
) (*inventory.Model, inventory.EntityID) {
	t.Helper()
	m, id := customResource("account", true)
	setCondition(m, id, "Ready", "False", "Reconciling", "working", t0)
	ctrl := newID(kube.KindDeployment, "ops", "account-controller")
	put(m, ctrl, t0, map[string]inventory.Value{
		kube.AttrAvailable: inventory.Number(available),
	})
	link(m, id, inventory.ManagedBy, ctrl)
	return m, id
}

// "Reconciling" from an object whose controller is not running is a
// controller that is down, not a provider at work: both detectors use
// the short window, so they see it fail in one evaluation.
func TestWorkWithItsControllerDownUsesTheShortWindow(t *testing.T) {
	for _, d := range []detection.Detector{Custom{}, Generic{}} {
		t.Run(d.Name(), func(t *testing.T) {
			down, id := managedAccount(t, 0)
			up, upID := managedAccount(t, 1)
			at := t0.Add(DefaultCustomFailing)

			assert.NotEmpty(t, evaluate(d, down, at, id, nil).Findings)
			assert.Empty(t, evaluate(d, up, at, upID, nil).Findings)
		})
	}
}

// The fallback detector waits the provisioning window too, so it does
// not report work in progress the custom resource detector holds.
func TestGenericWaitsTheProvisioningWindowForWork(t *testing.T) {
	m, id := customResource("account", true)
	setCondition(m, id, "Ready", "False", "Reconciling", "working", t0)

	early := evaluate(Generic{}, m, t0.Add(DefaultProvisioningGrace-1),
		id, nil)
	late := evaluate(Generic{}, m, t0.Add(DefaultProvisioningGrace), id,
		nil)

	assert.Empty(t, early.Findings)
	assert.NotEmpty(t, late.Findings)
}

package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// predatesFixture is a tool controller failing since controllerAt and
// one of its objects failing since secretAt, minutes after t0.
func predatesFixture(
	t *testing.T, controllerAt, secretAt int,
) (*fixture, inventory.EntityID, inventory.EntityID) {
	f := newFixture(t)
	f.now = t0.Add(4 * time.Hour)
	controllerPods(f, "secrets-system", "operator",
		"app.kubernetes.io/name=external-secrets", false)
	controller := inventory.CoreID(kube.KindDeployment, "secrets-system",
		"operator")
	f.fail(controller, detection.ModeUnavailable, failingH, controllerAt,
		"0 of 1 replicas are ready")
	return f, controller, externalSecretOf(f, "app-a", "credentials",
		secretAt)
}

// A controller that began failing long after its object did cannot
// have made the object fail; one that failed first, or within the
// margin, still explains it.
func TestEffectPredatesVetoesALateCause(t *testing.T) {
	tests := []struct {
		name                   string
		controllerAt, secretAt int
		blamed                 bool
	}{
		{"cause began first", 1, 2, true},
		{"cause began within the margin", 30, 1, true},
		{"cause began hours later", 180, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, controller, secret := predatesFixture(t, tt.controllerAt,
				tt.secretAt)
			c, ok := f.explain().CauseOf(secret)
			if blamed := ok && c.Root == controller; blamed != tt.blamed {
				t.Fatalf("controller blamed = %v, want %v (cause %v %s)",
					blamed, tt.blamed, c.Root, c.Row)
			}
		})
	}
}

// A cause whose start was stamped when kwatch began says nothing about
// when it really began: it is not vetoed.
func TestEffectPredatesTrustsOnlyRealStarts(t *testing.T) {
	f, controller, secret := predatesFixture(t, 180, 1)
	s := f.snapshot()
	s.Started = t0.Add(180 * time.Minute)
	c, ok := Explain(s).CauseOf(secret)
	if !ok || c.Root != controller {
		t.Fatalf("cause of %s = %v (ok %v), want %s", secret, c.Root, ok,
			controller)
	}
}

// The newest failure of the effect dates it: an effect that began to
// fail in a new way after the cause began is not vetoed.
func TestEffectPredatesReadsTheNewestFailure(t *testing.T) {
	f, controller, secret := predatesFixture(t, 180, 1)
	f.fail(secret, detection.ModeNotReconciling, failingH, 185,
		"the controller has not observed generation 2")
	c, ok := f.explain().CauseOf(secret)
	if !ok || c.Root != controller {
		t.Fatalf("cause of %s = %v (ok %v), want %s", secret, c.Root, ok,
			controller)
	}
}

// An init container is not timed against its own pod: the pod has been
// Pending since it was made hours ago, the container's newest failure
// began a minute ago, and it still keeps the pod from starting.
func TestEffectPredatesSparesAPartOfTheWorkload(t *testing.T) {
	f := newFixture(t)
	f.now = t0.Add(4 * time.Hour)
	_, api, _ := redisFixture(f, 1, 1)
	init := exitingInit(f, api[0], "", 239)
	requireCause(t, f.explain(), api[0], init.String())
}

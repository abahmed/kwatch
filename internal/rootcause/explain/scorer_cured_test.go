package explain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestLastCureNeedsTheSameFailureAndAQuietTime(t *testing.T) {
	flags := inventory.CoreID(kube.KindConfigMap, "shop", "flags")
	keys := inventory.CoreID(kube.KindSecret, "shop", "keys")
	api := inventory.CoreID(kube.KindDeployment, "shop", "api")
	cure := func(on inventory.EntityID, mode detection.Mode,
		before time.Duration) Cure {
		return Cure{On: on, Modes: []detection.Mode{mode},
			At: t0.Add(-before)}
	}
	crash := detection.ModeCrashLoop
	cases := map[string]struct {
		cures []Cure
		want  inventory.EntityID
	}{
		"same failure": {[]Cure{cure(flags, crash, time.Hour)}, flags},
		"other failure": {[]Cure{cure(flags, detection.ModeNoEndpoints,
			time.Hour)}, inventory.EntityID{}},
		"came straight back": {[]Cure{cure(flags, crash,
			time.Minute)}, inventory.EntityID{}},
		"the latest speaks": {[]Cure{cure(flags, crash, 3*time.Hour),
			cure(keys, crash, time.Hour)}, keys},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			pod := f.workload("shop", "api", 1)[0]
			f.crash(pod)
			s := f.snapshot()
			s.Cures = map[inventory.EntityID][]Cure{api: tc.cures}
			got, ok := newView(s).lastCure(pod)
			assert.Equal(t, !tc.want.IsZero(), ok)
			assert.Equal(t, tc.want, got.On)
		})
	}
}

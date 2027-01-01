package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
)

func TestUnjudgedFigureNotAboveUsualIsLeftOut(t *testing.T) {
	var f detection.Finding
	judgement{detection.NormalUnjudged, "restarts 11×/h vs a usual 12×/h",
		higher(11, 12, perHour)}.apply(&f)
	judgement{detection.NormalUnjudged, "restarts 12×/h vs a usual 12×/h",
		higher(12.2, 12, perHour)}.quote(&f)
	assert.Empty(t, f.Evidence)
}

func TestUnjudgedFigureAboveUsualIsKept(t *testing.T) {
	var f detection.Finding
	judgement{detection.NormalUnjudged, "restarts 2×/h vs a usual 0.1×/h",
		higher(2, 0.1, perHour)}.apply(&f)
	assert.Len(t, f.Evidence, 1)
}

func TestLowFigureIsNeverCalledUnusual(t *testing.T) {
	f := detection.Finding{Normal: detection.NormalUnusual}
	judgement{phrase: "memory 100Mi vs a usual 300Mi peak"}.quote(&f)
	assert.Empty(t, f.Evidence)
}

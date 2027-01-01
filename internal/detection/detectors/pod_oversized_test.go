package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
)

func TestOversizedRequestNamesTheSettingAndTheLargestNode(t *testing.T) {
	m := newTestModel()
	capNode(m, "n1", 6000, 16*gib, nil)
	capPod(m, "a", "n1", "Running", 2500, 0)
	pod := capPod(m, "big", "", "Pending", 64000, 0)
	got := evidenceMap(quantified(t, m, pod, cpuMsg))
	assert.Equal(t, []string{"6 CPU"}, got[detection.EvidenceLargestNode])
	place := oversizedPlace(testDetectorContext(m, podNodeNow), pod, cpuMsg)
	assert.Equal(t, &detection.Place{Object: pod, Container: "app",
		Path: "resources.requests.cpu", Value: "64"}, place)
}

func TestARequestANodeCouldHoldHasNoPlace(t *testing.T) {
	m := newTestModel()
	capNode(m, "n1", 6000, 16*gib, nil)
	capPod(m, "a", "n1", "Running", 5000, 0)
	pod := capPod(m, "big", "", "Pending", 2000, 0)
	assert.Nil(t, oversizedPlace(
		testDetectorContext(m, podNodeNow), pod, cpuMsg))
}

package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func TestOversizedSentenceSaysBothSizes(t *testing.T) {
	f := fitFacts(pair("needs", "250m CPU"), pair("needs", "64 GiB memory"),
		pair(detection.EvidenceExceedsNodes, "64 GiB memory"),
		pair(detection.EvidenceLargestNode, "16 GiB memory"))
	got := oversizedSentence(f)
	assert.Len(t, got, 1)
	assert.Empty(t, checkedSentences(f))
	assert.Empty(t, unclearSentences(f))
	assert.Equal(t, "Cause: it asks for 64 GiB memory, more than any node "+
		"it can use has (the largest has 16 GiB memory).", got[0].text)
	assert.Empty(t, oversizedSentence(fitFacts(pair("needs", "2 CPU"))))
}

func TestOversizedSentenceStaysUnderASchedulingCause(t *testing.T) {
	f := fitFacts(pair(detection.EvidenceExceedsNodes, "64 CPU"),
		pair(detection.EvidenceLargestNode, "6 CPU"))
	f.p.Cause = &rootcause.CauseRecord{Root: inventory.CoreID(
		rootcause.KindScheduling, "", "Insufficient cpu")}
	assert.Len(t, oversizedSentence(f), 1)
	want := detection.Place{Object: inventory.CoreID("deployment", "shop",
		"mail"), Container: "app", Path: "resources.requests.cpu",
		Value: "64"}
	f.members[0].Place = &want
	got, ok := f.fixPlace()
	assert.True(t, ok)
	assert.Equal(t, want, got)
	assert.Equal(t, "Fix: lower the CPU request of container app in "+
		"deployment/mail (now 64).", fixText(got, false))
	f.p.Cause.Root.Kind = "node"
	assert.Empty(t, oversizedSentence(f))
}

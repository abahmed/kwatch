package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func ruledOutIncident(checked ...string) Incident {
	return Incident{
		Root:    inventory.CoreID(kube.KindDeployment, "shop", "api"),
		Checked: checked,
	}
}

func TestRuledOutListsExactlyTheCheckedKinds(t *testing.T) {
	p := ruledOutIncident(string(kube.KindImage), string(kube.KindNode),
		string(kube.KindSecret))

	got := RuledOutOf(p, nil,
		"nothing in shop was changed in the last 30 minutes")

	assert.Equal(t, []string{"its node is healthy",
		"its image shows no pull errors and did not change",
		"its Secrets are there and did not change",
		"nothing in shop was changed in the last 30 minutes"}, got.Fine)
	assert.False(t, got.Also)
	assert.Empty(t, got.Unchecked)
}

func TestRuledOutSaysNothingWhenNothingWasChecked(t *testing.T) {
	got := RuledOutOf(ruledOutIncident(), nil, "")

	assert.True(t, got.Empty())
}

func TestRuledOutForAPossibleCauseUsesNouns(t *testing.T) {
	p := ruledOutIncident(string(kube.KindConfigMap),
		string(kube.KindSecret), string(kube.KindNode))
	p.Cause = &rootcause.CauseRecord{Score: 0.9,
		Rival: &rootcause.CauseRecord{Score: 0.88}}

	got := RuledOutOf(p, nil, "a quiet history is not said here")

	assert.True(t, got.Also)
	assert.Equal(t, []string{"its node", "its ConfigMaps and Secrets"},
		got.Fine)
}

func TestRuledOutSaysNothingForAConfidentCause(t *testing.T) {
	p := ruledOutIncident(string(kube.KindNode))
	p.Cause = &rootcause.CauseRecord{Score: 0.95}

	assert.True(t, RuledOutOf(p, nil, "").Empty())
}

func TestRuledOutSaysWhatCouldNotBeRead(t *testing.T) {
	report := []Section{
		{Check: CheckLogs, Status: SectionDenied, Reason: ReasonRBAC},
		{Check: CheckLogs, Status: SectionDenied, Reason: ReasonRBAC},
		{Check: CheckEvents, Status: SectionDenied, Reason: ReasonOff},
		{Check: CheckUsage, Status: SectionDenied},
		{Check: CheckNode, Status: SectionTimeout},
	}

	got := RuledOutOf(ruledOutIncident(), report, "")

	assert.Equal(t, []string{"kwatch cannot read pod logs here",
		"reading events is turned off in the configuration"},
		got.Unchecked)
}

func TestRuledOutSkipsANodeIncident(t *testing.T) {
	p := Incident{Root: inventory.CoreID(kube.KindNode, "", "n1"),
		Checked: []string{string(kube.KindZone)}}

	assert.True(t, RuledOutOf(p, nil, "quiet").Empty())
}

func TestRuledOutDropsAKindWithAFailingMember(t *testing.T) {
	cases := []struct {
		kind       inventory.Kind
		fine, also []string
	}{
		{kube.KindService, []string{"its node is healthy"},
			[]string{"its node"}},
		{kube.KindNode, []string{
			"the Services it uses are healthy"},
			[]string{"the Services it uses"}},
	}
	for _, c := range cases {
		p := ruledOutIncident(string(kube.KindService),
			string(kube.KindNode))
		id := inventory.CoreID(c.kind, "shop", "x")
		p.Members = map[detection.Key]detection.Finding{
			{Entity: id, Reason: "r"}: {Entity: id}}

		assert.Equal(t, c.fine, RuledOutOf(p, nil, "").Fine,
			string(c.kind))

		p.Cause = &rootcause.CauseRecord{Score: 0.9,
			Rival: &rootcause.CauseRecord{Score: 0.88}}
		assert.Equal(t, c.also, RuledOutOf(p, nil, "").Fine,
			string(c.kind))
	}
}

// A container that cannot pull its image says its image and registry
// are not fine, though neither has a finding of its own.
func TestRuledOutDropsTheImageAndRegistryOfAFailingPull(t *testing.T) {
	p := ruledOutIncident(string(kube.KindImage), string(kube.KindNode),
		string(kube.KindRegistry))
	c := inventory.CoreID(kube.KindContainer, "shop", "api-1/app")
	pull := detection.Finding{Entity: c, Reason: "ErrImagePull",
		Mode: detection.ModeImagePullRegistry}
	p.Members = map[detection.Key]detection.Finding{pull.Key(): pull}

	assert.Equal(t, []string{string(kube.KindNode)}, HealthyChecked(p))
	assert.Equal(t, []string{"its node is healthy"},
		RuledOutOf(p, nil, "").Fine)

	pull.Advisory = true
	p.Members = map[detection.Key]detection.Finding{pull.Key(): pull}
	assert.Equal(t, p.Checked, HealthyChecked(p))
}

// A pull that never asks the registry is about the image alone.
func TestRuledOutKeepsTheRegistryOfAPullThatNeverAsksIt(t *testing.T) {
	p := ruledOutIncident(string(kube.KindImage), string(kube.KindNode),
		string(kube.KindRegistry))
	c := inventory.CoreID(kube.KindContainer, "shop", "api-1/app")
	for _, mode := range []detection.Mode{detection.ModeImagePull,
		detection.ModeImagePullRegistry} {
		f := detection.Finding{Entity: c, Reason: "r", Mode: mode}
		p.Members = map[detection.Key]detection.Finding{f.Key(): f}
		assert.Equal(t, []string{string(kube.KindNode)},
			HealthyChecked(p), mode)
	}
	for _, mode := range []detection.Mode{detection.ModeImagePullInspect,
		detection.ModeImagePullInvalidName,
		detection.ModeImagePullNeverPull} {
		f := detection.Finding{Entity: c, Reason: "r", Mode: mode}
		p.Members = map[detection.Key]detection.Finding{f.Key(): f}
		assert.Equal(t, []string{string(kube.KindNode),
			string(kube.KindRegistry)}, HealthyChecked(p), mode)
	}
}

func TestRuledOutKeepsAKindWhoseMemberIsAdvisoryOrAbsent(t *testing.T) {
	p := ruledOutIncident(string(kube.KindService))
	assert.Equal(t, []string{"the Services it uses are healthy"},
		RuledOutOf(p, nil, "").Fine)

	id := inventory.CoreID(kube.KindService, "shop", "x")
	p.Members = map[detection.Key]detection.Finding{
		{Entity: id, Reason: "r"}: {Entity: id, Advisory: true}}
	assert.Equal(t, []string{"the Services it uses are healthy"},
		RuledOutOf(p, nil, "").Fine)
}

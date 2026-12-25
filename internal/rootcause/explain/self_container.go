package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/judge"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Pseudo modes of settings that can never work, whatever the program
// does: the kubelet's or the runtime's own words say so.
const (
	// ModeProbeProtocol is a probe that speaks another protocol than
	// the port it checks.
	ModeProbeProtocol detection.Mode = "Config.ProbeProtocol"
	// ModeMemoryBelowStart is a memory limit the container exceeds
	// before its program runs.
	ModeMemoryBelowStart detection.Mode = "Config.MemoryLimitBelowStart"
)

// impossibleSettingRows blame such a setting.
var impossibleSettingRows = []Row{
	{
		Name: RuleProbeProtocol,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeProbeProtocol}},
		Link: LinkSelf,
		Effect: podSide(detection.ModeProbe, detection.ModeNotReady,
			detection.ModeCrashLoop, detection.ModeRestarting),
		Prior: 0.8, Inside: true,
	},
	{
		Name: "memory-limit-too-low",
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeMemoryBelowStart}},
		Link: LinkSelf,
		Effect: podSide(detection.ModeCreateError, detection.ModeCrashLoop,
			detection.ModeRestarting, detection.ModeNotReady,
			detection.ModeExit),
		Prior: 0.8, Inside: true,
	},
}

// impossibleSettings are the modes of one container of failing.
func (v *view) impossibleSettings(
	container inventory.Entity, failing inventory.EntityID,
) []detection.Mode {
	var out []detection.Mode
	if v.probeSpeaksWrong(container.ID, failing) {
		out = append(out, ModeProbeProtocol)
	}
	if judge.HasMemoryLimit(container) &&
		(kube.KilledAtInit(attrText(container, kube.AttrMessage)) ||
			kube.KilledAtInit(attrText(container, kube.AttrLastMessage))) {
		out = append(out, ModeMemoryBelowStart)
	}
	return out
}

// probeSpeaksWrong reports a container (or its pod, failing) whose probe
// got an answer in another protocol.
func (v *view) probeSpeaksWrong(ids ...inventory.EntityID) bool {
	for _, id := range ids {
		for _, f := range v.s.Findings[id] {
			for _, e := range f.Evidence {
				if kube.ProbeWrongProtocol(e.Value) {
					return true
				}
			}
		}
	}
	return false
}

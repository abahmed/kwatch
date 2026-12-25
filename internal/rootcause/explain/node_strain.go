package explain

import (
	"regexp"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A strained node makes what runs on it slow: probes time out, pods
// take long to start, the kubelet kills a container that answers too
// late. It does not make a program exit by itself, or a port refuse a
// connection. Such pods share a busy node with many healthy ones.

// strainModes are the node modes that only slow its pods down.
var strainModes = []detection.Mode{detection.ModePressureStall,
	detection.ModePLEGSlow, detection.ModeEvicting}

// exitSIGTERM is the exit code of a program asked to stop.
const exitSIGTERM = 143

// tookTooLong is an error of something that did not finish in time.
var tookTooLong = regexp.MustCompile(`(?i)` + failtext.Timeout +
	`|deadline exceeded|too slow|took too long`)

// notFromStrain reports a pod whose failure a node that is only slow
// cannot cause: a container of it ended by itself, or its probe found
// nothing listening, and nothing it reports took too long.
func (v *view) notFromStrain(pod inventory.EntityID) bool {
	containers := v.s.Model.Related(pod, inventory.PartOf,
		inventory.Incoming)
	ids := append([]inventory.EntityID{pod}, containers...)
	for _, id := range ids {
		if v.hasMode(id, []detection.Mode{detection.ModeCrashLoopLiveness}) ||
			v.reportsTimeout(id) {
			return false
		}
	}
	if v.probeRefused(ids...) {
		return true
	}
	for _, id := range containers {
		e, ok := v.s.Model.Entity(id)
		if !ok {
			continue
		}
		code, ok := attrNumber(e, kube.AttrLastExitCode)
		if ok && code != 0 && code != exitSIGTERM &&
			len(v.s.Findings[id]) > 0 {
			return true
		}
	}
	return false
}

// reportsTimeout reports a container or pod whose findings or last
// output say something took too long.
func (v *view) reportsTimeout(id inventory.EntityID) bool {
	if e, ok := v.s.Model.Entity(id); ok {
		for _, attr := range []string{kube.AttrLastMessage,
			kube.AttrLastErrorLine} {
			if tookTooLong.MatchString(attrText(e, attr)) {
				return true
			}
		}
	}
	for _, f := range v.s.Findings[id] {
		for _, e := range f.Evidence {
			if tookTooLong.MatchString(e.Value) {
				return true
			}
		}
	}
	return false
}

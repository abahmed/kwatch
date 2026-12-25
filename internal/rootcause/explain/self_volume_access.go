package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ModeVolumeDenied is a program that stopped because it may not use a file
// on its own volume: its error names a path under a mount of a claim.
const ModeVolumeDenied detection.Mode = "Config.VolumeDenied"

// VolumeDeniedWeight is the support the volume's path in the error gives.
const VolumeDeniedWeight = 0.05

var volumeDeniedRow = Row{
	Name: RuleVolumeDenied,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeVolumeDenied}},
	Link:   LinkSelf,
	Effect: podSide(podFailures...),
	Prior:  0.8, Inside: true,
}

var (
	fileDenied = regexp.MustCompile(
		`(?i)\bpermission denied\b|\bEACCES\b|\bAccessDeniedException\b`)
	filePath = regexp.MustCompile(`/[\w.@+-]+(?:/[\w.@+-]+)*`)
)

// deniedOnVolume is the mount of a claim under which the last run of the
// container was denied a file. An error that names no path, or a path of
// the image, says nothing about the volume.
func deniedOnVolume(container inventory.Entity) (mount string, ok bool) {
	for _, attr := range []string{kube.AttrLastMessage,
		kube.AttrLastErrorLine} {
		line := attrText(container, attr)
		if !fileDenied.MatchString(line) {
			continue
		}
		for _, path := range filePath.FindAllString(line, -1) {
			for _, mount := range strings.Split(
				attrText(container, kube.AttrDataMounts), ",") {
				root := strings.TrimSuffix(mount, "/")
				if root != "" && (path == root ||
					strings.HasPrefix(path, root+"/")) {
					return mount, true
				}
			}
		}
	}
	return "", false
}

// scoreVolumeDenied says which volume, and as whom the container runs.
func scoreVolumeDenied(v *view, c *candidate) outcome {
	if !c.bestMatch().match.causeMode.Within(ModeVolumeDenied) {
		return outcome{}
	}
	for _, effect := range c.direct() {
		ids := []inventory.EntityID{effect}
		if effect.Kind == kube.KindPod {
			ids = v.s.Model.Related(effect, inventory.PartOf,
				inventory.Incoming)
		}
		for _, id := range ids {
			container, ok := v.s.Model.Entity(id)
			if !ok {
				continue
			}
			if mount, ok := deniedOnVolume(container); ok {
				return outcome{weight: VolumeDeniedWeight,
					code: rootcause.ProofVolumeDenied,
					fields: []string{mount,
						attrText(container, kube.AttrRunsAs)},
					text: "the error names a file on its volume"}
			}
		}
	}
	return outcome{}
}

func init() {
	scorers = append(scorers, scorer{"volume-denied", scoreVolumeDenied})
}

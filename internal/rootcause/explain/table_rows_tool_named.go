package explain

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// LinkNamedBy links a tool's object to another its own failure names.
const LinkNamedBy LinkType = "named-by-failure"

// toolNamedRows blame the object a failed tool object says it waits for:
// a Flux HelmRelease reports "HelmChart 'shop/web' is not ready", and the
// HelmChart fails with the reason.
var toolNamedRows = []Row{
	{
		Name: RuleToolNamesObject,
		Cause: Side{Group: AnyGroup, Kind: AnyKind, Custom: true,
			Modes: toolFailModes},
		Link: LinkNamedBy,
		Effect: Side{Group: AnyGroup, Kind: AnyKind, Custom: true,
			Modes: toolFailModes},
		Prior: toolChainPrior,
	},
}

// namedToolHops lead from a tool's object to the failing tool objects of
// its namespace that its own failure names (namesToolObject) or whose
// failure it repeats (repeatsFailure).
func (v *view) namedToolHops(id inventory.EntityID) []hop {
	if id.Group == "" || id.Namespace == "" {
		return nil
	}
	said := ""
	for _, f := range v.s.Findings[id] {
		if unhealthy(f) && anyModeMatches(toolFailModes, f.Mode) {
			said += " " + strings.ToLower(evidenceValue(f, "message"))
		}
	}
	if said == "" {
		return nil
	}
	var named []inventory.EntityID
	for to, findings := range v.s.Findings {
		if to != id && to.Group != "" && to.Namespace == id.Namespace &&
			(namesToolObject(said, to) || repeatsFailure(said, findings)) &&
			anyModeMatches(toolFailModes, worstMode(findings)) {
			named = append(named, to)
		}
	}
	return hopsTo(LinkNamedBy, sampleIDs(named)...)
}

// minRepeated is the shortest message that proves something when another
// object repeats it: a short one ("not ready") is anyone's.
const minRepeated = 25

// repeatsFailure reports a lower-case message that holds, among other
// words, the whole failure message of another object: an Argo Rollout that
// was aborted repeats what its AnalysisRun reports.
func repeatsFailure(said string, other []detection.Finding) bool {
	said = strings.TrimSpace(said)
	return slices.ContainsFunc(other, func(f detection.Finding) bool {
		message := strings.ToLower(evidenceValue(f, "message"))
		return unhealthy(f) && len(message) >= minRepeated &&
			len(message) < len(said) && strings.Contains(said, message)
	})
}

// namesToolObject reports a lower-case message that names id: by its kind
// and name, or as namespace/name.
func namesToolObject(said string, id inventory.EntityID) bool {
	name := strings.ToLower(id.Name)
	return mentionsWord(said, name) &&
		(strings.Contains(said, string(id.Kind)) ||
			strings.Contains(said, id.Namespace+"/"+name))
}

// worstMode is the mode of the first unhealthy finding, or none.
func worstMode(findings []detection.Finding) detection.Mode {
	for _, f := range findings {
		if unhealthy(f) {
			return f.Mode
		}
	}
	return ""
}

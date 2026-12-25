package compose

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// weightRefusal ranks the exact numbers of the refusing quota or limit
// range: they are the proof itself, above a change that may have caused
// them.
const weightRefusal = 0.85

// refusalSentences quote the refusing object's own numbers, read from
// the API server's FailedCreate text the finding carries:
// "ResourceQuota team-a: requests.memory 31.5Gi of 32Gi used; this pod
// asks 1Gi".
func refusalSentences(f caseFacts) []sentence {
	for _, m := range f.members {
		line := refusalLine(f, evidence(m, "event"))
		if line != "" {
			return []sentence{{part: partProof, weight: weightRefusal,
				text: line + "."}}
		}
	}
	return podSecuritySentences(f)
}

// podSecurityRefusal starts what the Pod Security check says it refuses.
const podSecurityRefusal = "violates PodSecurity "

// perContainer is the advice the check adds to each setting it refuses:
// `(container "app" must set securityContext...)`.
var perContainer = regexp.MustCompile(` \([^()]*\)?`)

// podSecuritySentences quote what the Pod Security check refuses about
// the pods, unless the namespace that sets the check is the cause and
// the message tells it already.
func podSecuritySentences(f caseFacts) []sentence {
	if f.p.Cause != nil && f.p.Cause.Root.Kind == kube.KindNamespace {
		return nil
	}
	for _, m := range f.members {
		_, said, ok := strings.Cut(evidence(m, "event"), podSecurityRefusal)
		if ok {
			level, refused, _ := strings.Cut(
				perContainer.ReplaceAllString(said, ""), ": ")
			return []sentence{{part: partProof, weight: weightRefusal,
				text: "Pod Security " + level + " refuses its pods: " +
					quoted(refused) + "."}}
		}
	}
	return nil
}

// refusalLine is the quota or limit range line of one message, or "".
// A limit range is named after the incident's root when that is one.
func refusalLine(f caseFacts, message string) string {
	if line := quotaLine(message, ""); line != "" {
		return line
	}
	name := ""
	if f.p.Root.Kind == kube.KindLimitRange {
		name = f.p.Root.Name
	}
	return limitLine(message, name)
}

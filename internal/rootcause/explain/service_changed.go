package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// serviceChangedRules blame an edit of the Service that a failing pod's
// own words name. Its ports, its selector or its type no longer carry
// the call, whatever part it was: the pods behind it may all be ready.
var serviceChangedRules = []Rule{{
	Row: Row{Name: RuleCalledServiceChanged,
		Cause: Side{Kind: kube.KindService, Modes: []detection.Mode{ModeSpecChanged}},
		Link:  LinkCalls,
		Effect: Side{Kind: kube.KindPod,
			Modes: stalledFailures},
		Prior: 0.7},
	Says:  "no longer carries the calls to it",
	About: "a network problem",
}}

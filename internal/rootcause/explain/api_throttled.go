package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// SignalAPIThrottled is a Kubernetes client quoting the API server's
// own refusal of a request under priority and fairness (HTTP 429): "the
// server has received too many requests and has asked us to try again
// later". A 429 from any other server reads differently and is not it.
const SignalAPIThrottled Signal = "api-throttled-error"

// apiThrottledRow blames the API server, while kwatch's own reading of
// its metrics shows it rejecting requests, for the pods that fail
// quoting that refusal. The error and the API server's finding agree;
// either alone is not enough.
var apiThrottledRow = Row{
	Name: RuleAPIServerThrottles,
	Cause: Side{Kind: kindAPIServer, Modes: []detection.Mode{
		detection.ModeThrottlingAPIServer}},
	Link: LinkServedBy,
	Effect: Side{Kind: kube.KindPod, Modes: podFailures,
		Signal: SignalAPIThrottled},
	// Above the shared signature (0.55): the words name who refused
	// the call. One workload refused alone may be the client that
	// floods the API server; several are its victims.
	Prior: 0.8, MinWorkloads: SharedMinWorkloads,
}

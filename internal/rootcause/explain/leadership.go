package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// SignalLeadershipLost is a program saying it stops because it could not
// renew its leader election Lease.
const SignalLeadershipLost Signal = "leadership-lost-error"

// ModeRenewsNoLeases is the API server as programs that lost their
// leadership saw it: each asked it to renew a Lease and it did not in
// time.
const ModeRenewsNoLeases detection.Mode = "API.RenewsNoLeases"

// leadershipLostRow blames the API server for elected programs that stop
// together because their Leases were not renewed: controllers, operators
// and the control plane's own. The Lease lives in the API server and
// nowhere else, so several unrelated programs share nothing nearer. One
// alone may have starved itself.
var leadershipLostRow = Row{
	Name: RuleLeadershipLost,
	Cause: Side{Kind: kindAPIServer,
		Modes: []detection.Mode{ModeRenewsNoLeases}},
	Link: LinkServedBy,
	Effect: Side{Kind: kube.KindPod, Modes: podFailures,
		Signal: SignalLeadershipLost},
	Prior: 0.75, MinWorkloads: SharedMinWorkloads,
}

// leadershipHops lead from a program that lost its leadership to the API
// server, which may show no finding of its own.
func (v *view) leadershipHops(id inventory.EntityID) []hop {
	if len(v.s.Findings[kube.APIServer]) > 0 ||
		len(v.leadershipModes(id)) == 0 {
		return nil
	}
	return []hop{{link: LinkServedBy, to: kube.APIServer}}
}

// leadershipModes is the API server's pseudo mode for effect.
func (v *view) leadershipModes(effect inventory.EntityID) []modeHealth {
	if len(v.s.Findings[effect]) == 0 ||
		!hasSignal(SignalLeadershipLost, v.text(effect)) {
		return nil
	}
	return pseudoFailing(ModeRenewsNoLeases)
}

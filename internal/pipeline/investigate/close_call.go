package investigate

import (
	"context"
	"strconv"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The checks kwatch can run to settle a close call, each read-only and
// bounded (kube.CloseCall): a DNS lookup of the endpoint's name and one
// TCP connect to its address. Others a reader might expect are not run:
// kwatch makes no readiness call to a workload and does not pull an
// image to see whether it can.

// closeCallCheck looks at what separates two close causes (tie.go), and at
// an external endpoint among them once. It adds its finding to
// the evidence and leads nothing.
func closeCallCheck() check {
	return check{name: incident.CheckCloseCall, title: "Check",
		budget: apiReadBudget, applies: closeCallApplies, adds: true,
		summary: readCloseCall}
}

// closeCallEndpoint returns the external endpoint among the two causes
// of a close call.
func closeCallEndpoint(
	p incident.Incident,
) (endpoint inventory.EntityID, ok bool) {
	cause := p.Cause
	if cause == nil || cause.Rival == nil {
		return endpoint, false
	}
	switch {
	case cause.Root.Kind == kube.KindExternalEndpoint:
		return cause.Root, true
	case cause.Rival.Root.Kind == kube.KindExternalEndpoint:
		return cause.Rival.Root, true
	}
	return endpoint, false
}

func closeCallApplies(p incident.Incident, model inventory.Reader) bool {
	_, ok := closeCallEndpoint(p)
	return ok || tieApplies(p, model)
}

// readCloseCall runs the check and words what it found, as a fact.
func readCloseCall(
	ctx context.Context, s Sources, p incident.Incident,
) Result {
	settleTie(ctx, s, p)
	endpoint, ok := closeCallEndpoint(p)
	if !ok || s.CloseCall == nil {
		return Result{}
	}
	found := s.CloseCall(ctx, endpoint.Name)
	noteConnection(ctx, s, p, endpoint, found)
	text := closeCallWords(found)
	if text == "" {
		return Result{}
	}
	return Result{Evidence: []incident.Fact{{Kind: incident.FactCheck,
		Subject: endpoint.Name, Text: text}}}
}

// closeCallWords says what the check found and, when it is a verdict,
// what it rules out. An inconclusive check states the fact and no
// verdict.
func closeCallWords(r kube.CloseCallResult) string {
	switch {
	case r.Blocked || r.Host == "":
		return ""
	case r.TimedOut:
		return "kwatch checked " + r.Endpoint + ": no answer in " +
			strconv.Itoa(int(kube.CloseCallTimeout.Seconds())) +
			" seconds."
	case !r.Resolved:
		return "kwatch checked: " + r.Host + " does not resolve."
	case r.Connected:
		return "kwatch checked: " + r.Host + " resolves from kwatch and " +
			"accepts a connection from kwatch."
	case r.Refused:
		return "kwatch checked: " + r.Host + " resolves from kwatch but " +
			"refuses connections."
	}
	return "kwatch checked: " + r.Host + " resolves from kwatch but a " +
		"connection from kwatch failed: " + r.Error + "."
}

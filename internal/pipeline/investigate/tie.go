package investigate

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Two causes that explain a failure equally well are told apart by looking
// once at what separates them. Each tieCheck knows one kind of look; what
// it finds goes to the engine as a note on the cause it is about
// (kube.CauseCheckNote), which then answers again. A new kind of look is a
// new row here and a kind in kube.CauseCheck.

// tieCheck looks at one of the two causes of a tie. ok is false when it
// does not apply or settles nothing.
type tieCheck struct {
	kind    kube.CauseCheckKind
	applies func(inventory.Reader, inventory.EntityID) bool
	blames  func(
		ctx context.Context, s Sources, p incident.Incident,
		cause inventory.EntityID,
	) bool
}

var tieChecks = []tieCheck{
	{kind: kube.CheckedLogNames, applies: hasNamedChange,
		blames: logNamesChange},
	{kind: kube.CheckedOwnLog, applies: isBackendWorkload,
		blames: ownLogError},
}

// tieCauses are the two causes of a close call, or nil.
func tieCauses(p incident.Incident) []inventory.EntityID {
	if p.Cause == nil || p.Cause.Rival == nil ||
		p.Cause.Root == p.Cause.Rival.Root {
		return nil
	}
	return []inventory.EntityID{p.Cause.Root, p.Cause.Rival.Root}
}

// tieApplies reports a tie one of the checks can look at.
func tieApplies(p incident.Incident, model inventory.Reader) bool {
	if model == nil {
		return false
	}
	for _, cause := range tieCauses(p) {
		for _, check := range tieChecks {
			if check.applies(model, cause) {
				return true
			}
		}
	}
	return false
}

// settleTie runs the checks on both causes and hands the engine the
// first that blames one and not the other. A check that blames both, or
// neither, settles nothing.
func settleTie(ctx context.Context, s Sources, p incident.Incident) {
	causes := tieCauses(p)
	if causes == nil || s.Evidence == nil || s.Now == nil {
		return
	}
	for _, check := range tieChecks {
		var blamed []inventory.EntityID
		for _, cause := range causes {
			if check.applies(s.Model, cause) &&
				check.blames(ctx, s, p, cause) {
				blamed = append(blamed, cause)
			}
		}
		if len(blamed) == 1 {
			s.Evidence(ctx, kube.CauseCheckNote(blamed[0],
				kube.CauseCheck{Kind: check.kind, Blames: true,
					At: s.Now().UTC()}))
			return
		}
	}
}

// noteConnection hands the engine what a connection to an endpoint
// outside the cluster showed. A refusal blames the endpoint. An answer
// clears it only when the other cause is on the way to it: it may accept
// connections and still fail its callers in another way.
func noteConnection(
	ctx context.Context, s Sources, p incident.Incident,
	endpoint inventory.EntityID, r kube.CloseCallResult,
) {
	if s.Evidence == nil || s.Now == nil {
		return
	}
	onTheWay := slices.ContainsFunc(tieCauses(p),
		func(id inventory.EntityID) bool { return pathKinds[id.Kind] })
	switch {
	case r.Refused, r.Connected && onTheWay:
		s.Evidence(ctx, kube.CauseCheckNote(endpoint, kube.CauseCheck{
			Kind: kube.CheckedConnection, Blames: r.Refused,
			At: s.Now().UTC()}))
	}
}

// pathKinds stand between a caller and what it calls.
var pathKinds = map[inventory.Kind]bool{
	"cluster-dns": true, kube.KindNetworkPolicy: true, kube.KindNode: true,
}

// tieChangeWindow is how far back the change of a cause is looked for.
const tieChangeWindow = 2 * time.Hour

// changeNames are the distinctive names of what cause changed: the keys of
// a ConfigMap or Secret, the variables of a pod template. A plain word
// ("image", "config") is in any log and names nothing.
func changeNames(
	model inventory.Reader, cause inventory.EntityID, since time.Time,
) []string {
	var out []string
	for _, change := range model.Changes(cause, since) {
		for _, f := range change.Fields {
			if name := lastName(f.Path); distinctive.MatchString(name) {
				out = append(out, strings.ToLower(name))
			}
		}
	}
	return out
}

// distinctive is a name of several parts: DB_HOST, app.yaml, max-conns,
// maxConns.
var distinctive = regexp.MustCompile(
	`^[A-Za-z][A-Za-z0-9]*([_.-][A-Za-z0-9]+)+$|^[a-z]+[A-Z][A-Za-z]+$`)

// lastName is the name a changed path ends in: the key of a data path, the
// name in brackets at its end, else the last segment.
func lastName(path string) string {
	if key, ok := strings.CutPrefix(path, "data."); ok {
		return key
	}
	if open := strings.LastIndexByte(path, '['); open >= 0 &&
		strings.HasSuffix(path, "]") {
		return path[open+1 : len(path)-1]
	}
	return path[strings.LastIndexByte(path, '.')+1:]
}

func hasNamedChange(model inventory.Reader, cause inventory.EntityID) bool {
	return len(changeNames(model, cause, time.Time{})) > 0
}

// logNamesChange reports a failing container whose log, all of what is
// read of it and not only its first error, names what cause changed.
func logNamesChange(
	ctx context.Context, s Sources, p incident.Incident,
	cause inventory.EntityID,
) bool {
	names := changeNames(s.Model, cause, s.Now().Add(-tieChangeWindow))
	if len(names) == 0 || s.Logs == nil {
		return false
	}
	for _, c := range crashContainers(s.Model, p) {
		text := strings.ToLower(strings.Join(s.Logs(ctx, c), "\n"))
		if slices.ContainsFunc(names, func(name string) bool {
			return strings.Contains(text, name)
		}) {
			return true
		}
	}
	return false
}

func isBackendWorkload(_ inventory.Reader, cause inventory.EntityID) bool {
	return incident.IsWorkload(cause.Kind)
}

// ownLogError reports a workload whose running pods log an error of their
// own: not one they write all the time, and not a failing call, which
// blames what they call. The workload that fails logs errors whatever
// the cause is, so its own log settles nothing.
func ownLogError(
	ctx context.Context, s Sources, p incident.Incident,
	cause inventory.EntityID,
) bool {
	if s.CurrentLogs == nil {
		return false
	}
	pods := workloadPods(s.Model, cause)
	if len(pods) == 0 || slices.ContainsFunc(incidentPods(s.Model, p),
		func(id inventory.EntityID) bool {
			return slices.Contains(pods, id)
		}) {
		return false
	}
	for _, c := range containersOf(s.Model, p, pods[0]) {
		lines := s.Usual.Unusual(c, s.CurrentLogs(ctx, c))
		line := kube.FirstErrorLine(lines)
		if line != "" && !s.Usual.Usual(c, line) &&
			!kube.IsCallFailure(line) {
			return true
		}
	}
	return false
}

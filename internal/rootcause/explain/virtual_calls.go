package explain

import (
	"net"
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Links read from error text, not from stored relations.
const (
	// LinkCalls: the effect calls the cause over the network, as its
	// error text says ("dial tcp db.example.com:5432").
	LinkCalls LinkType = "calls"
	// LinkSharesError: the effect fails with the error the cause
	// stands for.
	LinkSharesError LinkType = "shares-error"
)

// Virtual kinds read from error text. They let a storm with no
// Kubernetes object to blame still become one incident.
const (
	// KindExternalEndpoint is a network endpoint outside the cluster
	// objects kwatch watches, such as "db.example.com:5432", named in
	// error text or in a pod's configuration (see kube.KindExternalEndpoint).
	KindExternalEndpoint = kube.KindExternalEndpoint
	// KindFailureSignature is one error message several workloads
	// fail with, normalised so IDs and numbers do not split it. Its
	// name is built by signatureName.
	KindFailureSignature inventory.Kind = "failure-signature"
)

// Pseudo modes of the virtual kinds above.
const (
	// ModeEndpointFailing is an endpoint its callers cannot use. A
	// finer mode says how: "EndpointFailing.Refused".
	ModeEndpointFailing detection.Mode = "EndpointFailing"
	// ModeSharedSignature is an error several workloads share.
	ModeSharedSignature detection.Mode = "SharedSignature"
)

// callerFailures are the modes of a workload that fails because a
// call failed: it crashes or exits. Probe and pull failures are left
// out: the probe is the kubelet's call, and pulls have the registry.
// An init container that exits (InitError) is an exit too: between
// its exit and the kubelet's back-off it is the pod's only failure,
// and its log names the call as well as a crash's does.
var callerFailures = []detection.Mode{
	detection.ModeCrashLoop, detection.ModeRestarting, detection.ModeExit,
	detection.ModeFailed, detection.ModeError, detection.ModeInitError}

// stalledFailures are the modes of a pod whose own words may say why it
// does not work: callerFailures, and those of a program that runs on.
// One error at start-up (a database not reachable yet) makes some pods
// exit, others wait in an init container, others stay not ready until a
// probe ends them: the mode differs, the words do not. They count only
// where something besides the words agrees: the called Service exists
// and is broken, or other workloads say the same. The words must be the
// program's own (callTexts, signatureOf), never the kubelet's probe's.
var stalledFailures = callerFailuresAnd(detection.ModeInitWaiting,
	detection.ModeNotReady, detection.ModeProbeReadiness,
	detection.ModeProbeStartup, detection.ModeProbeLiveness)

// unreadyCallers are callerFailures and the modes of a pod that stays
// up but is not ready. Why: a service whose database or cache refuses
// it often keeps running and fails its readiness probe instead of
// crashing; its own log names the call (kube.AttrProbeLogLine), never
// the kubelet's probe message (callTexts leaves that out).
var unreadyCallers = callerFailuresAnd(detection.ModeNotReady,
	detection.ModeProbeReadiness)

// callerFailuresAnd is callerFailures plus further modes of a pod that
// depends on the call.
func callerFailuresAnd(more ...detection.Mode) []detection.Mode {
	return append(append([]detection.Mode(nil), callerFailures...), more...)
}

// calledRows cover failures that only error text connects: many
// workloads failing on one external endpoint, or with one error.
var calledRows = []Row{
	{
		// A dependency a pod is configured to call, which kwatch's own
		// probe finds refusing connections. The probe is the proof, so
		// the callers' errors need not name it, and one workload is
		// enough: the endpoint is down whoever calls it.
		Name: RuleExternalEndpointUnreachable,
		Cause: Side{Kind: KindExternalEndpoint,
			Modes: []detection.Mode{detection.ModeActiveProbe}},
		Link:   LinkCalls,
		Effect: Side{Kind: kube.KindPod, Modes: callerFailures},
		Prior:  0.75,
	},
	{
		Name: RuleExternalEndpointFailing,
		Cause: Side{Kind: KindExternalEndpoint,
			Modes: []detection.Mode{ModeEndpointFailing}},
		Link: LinkCalls,
		// No Signal on the effect's text: calledModes already holds the
		// call to the failure its own words name (endpointIn's class),
		// and an unready pod's words are its containers' log lines,
		// which the effect's text does not carry. The modes are those
		// of a shared signature: a pod liveness kills while it waits
		// on the endpoint names it in its own log as a crash does, and
		// the endpoint its callers fail on is a more specific cause
		// than the words they share.
		Effect: Side{Kind: kube.KindPod, Modes: stalledFailures},
		// Under the cluster DNS rows: when name resolution fails for
		// everyone, the DNS outage is the better cause.
		Prior: 0.65, MinWorkloads: EndpointMinWorkloads,
	},
	{
		// The weakest row: the words match, nothing names a cause.
		// It still makes one incident of a storm instead of one per
		// workload.
		Name: "shared-failure-signature",
		Cause: Side{Kind: KindFailureSignature,
			Modes: []detection.Mode{ModeSharedSignature}},
		Link:   LinkSharesError,
		Effect: podSide(stalledFailures...),
		Prior:  0.55, MinWorkloads: SignatureMinWorkloads,
	},
}

// calledHops lead from a failing pod to the endpoint its error names,
// or else to the error signature it shares with others.
func (v *view) calledHops(pod inventory.EntityID) []hop {
	if !v.unitGate(pod) {
		return nil
	}
	// Both hops are offered. Why: an endpoint only counts when
	// EndpointMinWorkloads workloads name the same one, and pods that
	// each name a different address (a pod IP, a changing port) would
	// otherwise never reach the signature they all share. The rows'
	// priors and minimums decide which one stands.
	var hops []hop
	if endpoint, ok := v.calledEndpoint(pod); ok {
		hops = append(hops, v.outsideHops(pod, endpoint)...)
	}
	if name, ok := v.signatureOf(pod); ok {
		hops = append(hops, hop{link: LinkSharesError, to: inventory.CoreID(
			KindFailureSignature, "", name)})
	}
	return hops
}

// calledModes are the pseudo modes of an endpoint or a signature, read
// from the effect: it fails only for the effects that name it.
func (v *view) calledModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	switch {
	case id.Kind == KindExternalEndpoint && link == LinkCalls:
		if modes := v.evidenceModes(id, effect, link); len(modes) > 0 {
			return modes
		}
		if class, ok := v.calledClass(effect, id.Name); ok &&
			!v.endpointAnswers(id, effect) {
			return pseudoFailing(v.endpointMode(id, effect) + "." + class)
		}
	case id == ClusterEgress && link == LinkCalls:
		if v.outsideUnreachable(effect) {
			return pseudoFailing(ModeEgressDown)
		}
	case id.Kind == KindFailureSignature && link == LinkSharesError:
		if name, ok := v.signatureOf(effect); ok && name == id.Name {
			return pseudoFailing(ModeSharedSignature)
		}
	}
	return nil
}

// probeEvidenceLabel labels the kubelet's own probe failure message. Its
// address is the kubelet's call to the pod, never one the pod makes.
const probeEvidenceLabel = "probe"

// callOf is the endpoint the failing pod of id names in its errors,
// in any mode that may share a signature (stalledFailures): a pod
// killed by liveness while it starts names its call in its own log.
func (v *view) callOf(id inventory.EntityID) (endpointCall, bool) {
	unit, ok := v.unitOf(id)
	if !ok {
		return v.loggedOutsideCall(id)
	}
	if cached, ok := v.calls[unit]; ok {
		return cached, cached.endpoint != ""
	}
	var found endpointCall
	for _, f := range v.unitFindingsIn(unit, stalledFailures) {
		for _, text := range v.callTexts(f) {
			call, ok := endpointIn(text)
			if ok && !v.inCluster(endpointHost(call.endpoint), unit) {
				found = call
				break
			}
		}
		if found.endpoint != "" {
			break
		}
	}
	v.calls[unit] = found
	return found, found.endpoint != ""
}

// probeVerdict reports the kubelet's words about a probe, whatever label
// carries them: the address in them is the pod's own.
func probeVerdict(text string) bool {
	return probeFailedWords.MatchString(text)
}

var probeFailedWords = regexp.MustCompile(
	`^(Startup|Readiness|Liveness) probe (failed|errored)`)

// callTexts are the words of a failing unit that may name a call: the
// evidence of its finding, except the kubelet's own probe message, and
// the own log lines (of its containers, for a pod) the finding does not
// quote.
func (v *view) callTexts(f detection.Finding) []string {
	var out []string
	for _, e := range f.Evidence {
		if e.Label != probeEvidenceLabel && !probeVerdict(e.Value) {
			out = append(out, e.Value)
		}
	}
	// A pod's finding reads its containers' lines: a pod that stays
	// unready keeps naming its call after its probe's events age out.
	return append(out, v.ownLogLines(f.Entity)...)
}

// signatureOf is the error signature of the failing pod of id, read
// from its containers' own error messages (the "error" evidence: the
// last termination message, or, when that is empty, the first error line
// of the previous log, see detectors/container.go), never from event
// text every crash shares. The text is only normalised, never
// interpreted.
func (v *view) signatureOf(id inventory.EntityID) (string, bool) {
	unit, ok := v.unitOf(id)
	if !ok {
		return "", false
	}
	if cached, ok := v.signatures[unit]; ok {
		return cached, cached != ""
	}
	name := ""
	for _, f := range v.unitFindingsIn(unit, stalledFailures) {
		name = v.findingSignature(f)
		if name != "" {
			break
		}
	}
	v.signatures[unit] = name
	return name, name != ""
}

// findingSignature names the error of one finding: its "error"
// evidence, else the previous log line the finding does not quote (of
// the pod's containers, for a finding on the pod).
func (v *view) findingSignature(f detection.Finding) string {
	texts := []string{}
	for _, e := range f.Evidence {
		if e.Label == detection.EvidenceError ||
			e.Label == detection.EvidenceProbeLog {
			texts = append(texts, e.Value)
		}
	}
	texts = append(texts, v.rawLogLines(f.Entity)...)
	for _, text := range texts {
		if signature := normalizeSignature(text); signature != "" {
			return signatureName(signature)
		}
	}
	return ""
}

// ownLogLines are the previous log lines of a container, or of each
// container of a pod, in a stable order.
func (v *view) ownLogLines(id inventory.EntityID) []string {
	ids := []inventory.EntityID{id}
	if id.Kind == kube.KindPod {
		ids = v.s.Model.Related(id, inventory.PartOf, inventory.Incoming)
		sortIDs(ids)
	}
	var out []string
	for _, c := range ids {
		if line := v.previousLogLine(c); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// rawLogLines are the own log lines of a container, or of each
// container of a pod, whether a finding quotes them or not: a
// signature is the same error however it was reported.
func (v *view) rawLogLines(id inventory.EntityID) []string {
	ids := []inventory.EntityID{id}
	if id.Kind == kube.KindPod {
		ids = v.s.Model.Related(id, inventory.PartOf, inventory.Incoming)
		sortIDs(ids)
	}
	var out []string
	for _, c := range ids {
		if e, ok := v.s.Model.Entity(c); ok && c.Kind ==
			kube.KindContainer {
			if line := ownLine(e); line != "" {
				out = append(out, line)
			}
		}
	}
	return out
}

// unitOf is the pod that fails for id: the pod itself, or a
// container's pod.
func (v *view) unitOf(id inventory.EntityID) (inventory.EntityID, bool) {
	switch id.Kind {
	case kube.KindPod:
		return id, true
	case kube.KindContainer:
		return v.podOf(id)
	}
	return inventory.EntityID{}, false
}

// unitFindings are the unhealthy findings of a pod and its containers
// that a failed call can explain, in a stable order.
func (v *view) unitFindings(pod inventory.EntityID) []detection.Finding {
	return v.unitFindingsIn(pod, callerFailures)
}

// unitFindingsIn are the unhealthy findings of a pod and its containers
// in one of modes, in a stable order.
func (v *view) unitFindingsIn(
	pod inventory.EntityID, modes []detection.Mode,
) []detection.Finding {
	ids := append([]inventory.EntityID{pod}, v.s.Model.Related(
		pod, inventory.PartOf, inventory.Incoming)...)
	sortIDs(ids)
	var out []detection.Finding
	for _, id := range ids {
		for _, f := range v.s.Findings[id] {
			if unhealthy(f) && anyModeMatches(modes, f.Mode) {
				out = append(out, f)
			}
		}
	}
	return out
}

// inCluster reports whether host is the pod itself or a Service of the
// cluster: "localhost", "db.shop.svc", "db" when the pod's namespace
// has a Service db, or a pod of a Service by its stable name.
func (v *view) inCluster(host string, pod inventory.EntityID) bool {
	if _, named := v.governingService(host, pod); named ||
		clusterLocal(host) || v.addressInModel(host) {
		return true
	}
	name, namespace, qualified := cutLabel(host)
	if !qualified {
		namespace = pod.Namespace
	}
	// "cache.data" in a cluster with a namespace data names its Service
	// cache, even one that was deleted: never a host outside.
	if qualified && namespace != "" && v.s.Model.Exists(
		inventory.CoreID(kube.KindNamespace, "", namespace)) {
		return true
	}
	return v.s.Model.Exists(inventory.CoreID(kube.KindService, namespace,
		name))
}

// addressInModel reports an IP address that is the ClusterIP of a
// Service or the address of a pod the model holds: a call to it stays
// inside the cluster, whatever the caller's error text spells.
func (v *view) addressInModel(host string) bool {
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	index := v.addresses()
	_, service := index.services[ip.String()]
	_, pod := index.pods[ip.String()]
	return service || pod || index.slices[ip.String()]
}

// cutLabel splits "db.shop" into the Service name and namespace. A
// host with more labels is a domain name, never a Service.
func cutLabel(host string) (name, namespace string, qualified bool) {
	name, namespace, qualified = strings.Cut(host, ".")
	if qualified && strings.Contains(namespace, ".") {
		return host, "", true
	}
	return name, namespace, qualified
}

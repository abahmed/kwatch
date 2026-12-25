package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// nextSteps suggests read-only commands for the real objects first, then
// clearly labelled changes. Names are shell-quoted; secret values are
// never printed. A cause the evidence proves (an image not built for
// the node's CPU) leads with its own steps.
func nextSteps(
	p incident.Incident, members []detection.Finding,
) []notification.Step {
	return append(archSteps(p, members), causeSteps(p, members)...)
}

// causeSteps are the steps for the incident's cause or root.
func causeSteps(
	p incident.Incident, members []detection.Finding,
) []notification.Step {
	if root := p.Root; finalizerCause(p.Cause) &&
		incident.IsWorkload(root.Kind) {
		return []notification.Step{{
			Text: "See whether the controller that handles the " +
				"finalizer runs",
			Command: "kubectl get " + string(root.Kind) + " " +
				quote(root.Name) + namespaceFlag(root.Namespace),
		}}
	}
	if own := logBurst(p, members); own != nil {
		return logBurstSteps(*own)
	}
	if own := logMissing(p, members); own != nil {
		return logMissingSteps(*own)
	}
	if m, ok := orphanedAttachment(p.Root, members); ok {
		return orphanedAttachmentSteps(p.Root, m)
	}
	if steps := orphanFinalizerSteps(p, members); steps != nil {
		return steps
	}
	if root := p.Root; dependencyLogCause(p.Cause) &&
		incident.IsWorkload(root.Kind) {
		return append(dependencySteps(p.Cause, root.Namespace,
			root.Name), symptomSteps(knownOwners(p), members)...)
	}
	if steps := kindOnlySteps(p, members); steps != nil {
		return append(steps, rootSteps(p, members)...)
	}
	steps := append(rootSteps(p, members),
		webhookLeftoverSteps(p, members)...)
	return append(steps, endpointSteps(p)...)
}

// rootSteps suggests the steps for the incident's root.
func rootSteps(
	p incident.Incident, members []detection.Finding,
) []notification.Step {
	if incident.IsWorkload(p.Root.Kind) && onlyPausedEdit(members) {
		return pausedSteps(p.Root)
	}
	return rootKindSteps(p, members)
}

// rootKindSteps chooses the steps by the kind of the root.
func rootKindSteps(
	p incident.Incident, members []detection.Finding,
) []notification.Step {
	root := p.Root
	switch {
	case rolloutCause(p, members):
		return rolloutSteps(root, p.Cause, pullFailure(members),
			knownOwners(p))
	case root.Kind == kube.KindNode && !nodeRemoved(p):
		return nodeRootSteps(p)
	case root.Kind == kube.KindSecret:
		return secretSteps(root, members)
	case root.Kind == kube.KindHelmRelease && root.Group == "":
		return helmSteps(root, p.Cause, members)
	case root.Kind == kube.KindConfigMap:
		return []notification.Step{{
			Text: "Check the object the pods depend on",
			Command: "kubectl get configmap " + quote(root.Name) +
				namespaceFlag(root.Namespace) + " -o yaml",
		}}
	case webhookKind(root.Kind) && p.Cause != nil &&
		p.Cause.Root == root:
		return webhookSteps(root, p.Cause)
	case atZero(p.Cause, root):
		return atZeroSteps(root)
	case controlPlaneSteps(root) != nil:
		return controlPlaneSteps(root)
	case root.Kind == kube.KindPVC:
		return claimSteps(root, p.Cause)
	}
	return symptomSteps(knownOwners(p), members)
}

// webhookSteps look at a webhook or policy that is the cause.
func webhookSteps(
	root inventory.EntityID, cause *rootcause.CauseRecord,
) []notification.Step {
	// Its pods may look healthy; what fails is the call.
	text := "Check the webhook's backend and timeout"
	if deniedCause(cause) {
		text = "See the policy that denies the pods"
	}
	return []notification.Step{{Text: text,
		Command: "kubectl get " + string(root.Kind) + " " +
			quote(root.Name) + " -o yaml"}}
}

// claimSteps look at a volume claim, or at the ones that exist when it
// does not: there is nothing to describe.
func claimSteps(
	root inventory.EntityID, cause *rootcause.CauseRecord,
) []notification.Step {
	if !claimFull(cause) && claimMissing(cause) {
		return []notification.Step{{
			Text:    "See the volume claims that exist",
			Command: "kubectl get pvc" + namespaceFlag(root.Namespace),
		}}
	}
	text := "See why the volume claim is not usable"
	if claimFull(cause) {
		text = "Check the size and capacity of the full volume claim"
	}
	return []notification.Step{{Text: text,
		Command: "kubectl describe pvc " + quote(root.Name) +
			namespaceFlag(root.Namespace)}}
}

// knownOwners are the objects a failing pod's controller is looked up
// in: the incident's root and what it impacts.
func knownOwners(p incident.Incident) []inventory.EntityID {
	return append([]inventory.EntityID{p.Root}, p.Impact...)
}

// webhookKind reports an admission webhook configuration.
func webhookKind(kind inventory.Kind) bool {
	return kind == kube.KindValidatingHook ||
		kind == kube.KindMutatingWebhook
}

// nodeRemoved reports a node root whose blamed change deleted it: it
// can no longer be described.
func nodeRemoved(p incident.Incident) bool {
	return p.Cause != nil && p.Cause.Change != nil &&
		p.Cause.Change.Deleted && p.Cause.Change.Entity == p.Root
}

// rolloutSteps open with the rollout state, or with the events of a
// pod that cannot pull its image (pull is its finding), where the
// registry's answer is, then say how to undo the blamed release, when
// kwatch can stand behind that (undoSteps). An undo goes only to a
// known revision: a bare undo goes to whatever revision is previous at
// the time it runs. known are where the pod's controller is looked up.
func rolloutSteps(
	workload inventory.EntityID, cause *rootcause.CauseRecord,
	pull *detection.Finding, known []inventory.EntityID,
) []notification.Step {
	steps := []notification.Step{
		{Text: "See the rollout state",
			Command: "kubectl rollout status " + rolloutRef(workload) +
				namespaceFlag(workload.Namespace)},
	}
	if pull != nil {
		steps = containerSteps(append(known, workload), *pull)
	}
	return append(steps, undoSteps(workload, cause)...)
}

// rolloutCause reports an incident of a workload blamed on a change of
// it that still explains its members: a creation is no change to
// revert (the workload never ran, and its own error is where to look),
// and members that only say it is scaled to zero or paused are no
// longer what the change broke (staleChange). Nor did it break pods that
// are still pulling their image.
func rolloutCause(
	p incident.Incident, members []detection.Finding,
) bool {
	return p.Cause != nil && p.Cause.Change != nil &&
		!p.Cause.Change.Created && incident.IsWorkload(p.Root.Kind) &&
		!staleChange(members) && !onlyPulling(members)
}

// pullFailure is the first failing member that cannot pull its image.
func pullFailure(members []detection.Finding) *detection.Finding {
	for _, m := range failing(members) {
		if m.Entity.Kind == kube.KindContainer && pullReasons[m.Reason] {
			return &m
		}
	}
	return nil
}

// pullReasons are the waiting reasons of a container whose image cannot
// be used.
var pullReasons = map[string]bool{
	reasons.ErrImagePull: true, reasons.ImagePullBackOff: true,
	reasons.InvalidImageName: true, reasons.ErrImageNeverPull: true,
	reasons.ImageInspectError: true,
}

func nodeSteps(node inventory.EntityID) []notification.Step {
	name := quote(node.Name)
	return []notification.Step{
		{Text: "Check the node's conditions and recent events",
			Command: "kubectl describe node " + name},
		{Text: "List the pods running on it",
			Command: "kubectl get pods -A -o wide --field-selector " +
				quote("spec.nodeName="+node.Name)},
	}
}

// nodeRootSteps are the steps for a node root that still exists.
func nodeRootSteps(p incident.Incident) []notification.Step {
	if p.Cause != nil && p.Cause.Rule == explain.RowNodePullsThrottled {
		return pullThrottleSteps(p.Root)
	}
	return nodeSteps(p.Root)
}

// pullThrottleSteps are for pulls a node's kubelet holds back under its
// own pull rate limit: they clear as it retries, and they come back
// while many pods start on one node at once.
func pullThrottleSteps(node inventory.EntityID) []notification.Step {
	return []notification.Step{
		{Text: "See the pulls the kubelet held back",
			Command: "kubectl get events -A --field-selector " +
				"reason=Failed"},
		{Text: "It clears by itself as the kubelet retries; if it " +
			"keeps happening, start fewer pods on node " + node.Name +
			" at once, or raise registryPullQPS and registryBurst in " +
			"its kubelet configuration"},
	}
}

// neverStarted are container waiting reasons of a container that has no
// previous run, so it has no previous logs to read.
var neverStarted = map[string]bool{
	reasons.ErrImagePull:         true,
	reasons.ImagePullBackOff:     true,
	reasons.InvalidImageName:     true,
	reasons.ImageInspectError:    true,
	reasons.CreateConfigError:    true,
	reasons.CreateContainerError: true,
	reasons.ErrImageNeverPull:    true,
	reasons.ContainerCreating:    true,
	reasons.PodInitializing:      true,
	reasons.RegistryUnavailable:  true,
}

// virtualKinds are entities kwatch models that are not API objects, so
// kubectl cannot describe them.
var virtualKinds = map[inventory.Kind]bool{
	kube.KindRegistry: true, kube.KindImage: true, kube.KindZone: true,
	kube.KindNodePool: true, kube.KindEndpoint: true,
	kube.ClusterDNS.Kind: true, kube.APIServer.Kind: true,
	kube.Etcd.Kind: true, rootcause.KindScheduling: true,
	kube.Scheduler.Kind: true, kube.ControllerManager.Kind: true,
	explain.KindExternalEndpoint: true, explain.KindFailureSignature: true,
	explain.ClusterEgress.Kind: true,
}

// symptomSteps read the first member; known are where a pod's
// controller is looked up (knownOwners).
func symptomSteps(
	known []inventory.EntityID, members []detection.Finding,
) []notification.Step {
	if len(members) == 0 {
		return nil
	}
	if steps := evictedSteps(known, members); steps != nil {
		return steps
	}
	s := stepMember(members)
	id := s.Entity
	if id.Kind == kube.KindContainer {
		return containerSteps(known, s)
	}
	if virtualKinds[id.Kind] {
		return nil
	}
	if ref := podRefOf(known, id); id.Kind == kube.KindPod && ref.owned() {
		return []notification.Step{{
			Text:    "See the pods' state and events",
			Command: "kubectl describe " + ref.describe() + ref.ns,
		}}
	}
	return []notification.Step{{
		Text: "See the object's state and events",
		Command: "kubectl describe " + string(id.Kind) + " " +
			quote(id.Name) + namespaceFlag(id.Namespace),
	}}
}

// evictedSteps reads an evicted pod's state: the kubelet removed it, so
// its containers have no crash output and the pod's status says why.
// An evicted pod of a controller is described with its replacement.
func evictedSteps(
	known []inventory.EntityID, members []detection.Finding,
) []notification.Step {
	for _, m := range members {
		if m.Reason != reasons.Evicted && m.Mode != detection.ModeEvicted {
			continue
		}
		ref := podRefOf(known, m.Entity)
		return []notification.Step{{
			Text:    "See why the pod was evicted",
			Command: "kubectl describe " + ref.describe() + ref.ns,
		}}
	}
	return nil
}

// containerSteps read a failing container. Its pod is named only when
// it has no controller that would replace it (podRef); otherwise the
// steps read it through the controller, so they still work after the
// pod is replaced.
func containerSteps(
	known []inventory.EntityID, s detection.Finding,
) []notification.Step {
	ref := podRefOf(known, s.Entity)
	if neverStarted[s.Reason] || s.Mode == detection.ModeUnknownWaiting {
		// An unknown waiting reason says nothing of a previous run, so
		// the pod's state and events are the safe thing to read.
		return []notification.Step{{
			Text:    "See why the container cannot start",
			Command: "kubectl describe " + ref.describe() + ref.ns,
		}}
	}
	if s.Reason == reasons.InitContainerWaiting {
		// It is still running: its current output is what to read.
		return append([]notification.Step{{
			Text:    "Read what the init container is printing",
			Command: "kubectl logs " + ref.logs() + ref.ns,
		}}, ref.pickPodStep()...)
	}
	steps := nodeOOMSteps(s)
	if ranBefore(s) {
		steps = append(steps, notification.Step{
			Text:    "Read the output of the last crash",
			Command: "kubectl logs " + ref.logs() + ref.ns + " --previous",
		})
		steps = append(steps, ref.pickPodStep()...)
	} else {
		steps = append(steps, currentRunSteps(ref)...)
	}
	steps = append(steps, probeCheckStep(ref, s)...)
	if s.Reason == reasons.OOMKilled {
		steps = append(steps, notification.Step{
			Text:    "Compare memory use with the limit",
			Command: "kubectl top pod " + ref.usage(),
		})
		steps = append(steps, memorySteps(s)...)
	}
	return steps
}

func splitContainer(name string) (string, string) {
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '/' {
			return name[:i], name[i+1:]
		}
	}
	return name, ""
}

func namespaceFlag(namespace string) string {
	if namespace == "" {
		return ""
	}
	return " -n " + quote(namespace)
}

// quote shell-quotes a value unless it only holds characters that are
// safe unquoted in POSIX shells.
func quote(value string) string {
	if value != "" && strings.Trim(value, safeShell) == "" {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

const safeShell = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ" +
	"0123456789-_./=:@"

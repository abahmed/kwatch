package explain

import (
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ModeOwnResolver is a pod that does not ask the cluster DNS and fails to
// look up a Service that exists: only the cluster DNS knows its name.
const ModeOwnResolver detection.Mode = "Config.OwnResolver"

// ModeOwnResolverUnnamed is such a pod whose client only says that it is
// not connected, while no Ready pod asks the same DNS servers.
const ModeOwnResolverUnnamed = ModeOwnResolver + ".Unnamed"

// ownResolverUnnamedRow is ownResolverRow for an error with no name in it.
var ownResolverUnnamedRow = Row{
	Name: RuleOwnResolver,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeOwnResolverUnnamed}},
	Link:   LinkSelf,
	Effect: Side{Kind: kube.KindPod, Modes: podFailures},
	Prior:  0.7, Inside: true,
}

// ownResolverRow blames a workload whose pods are set to look names up
// elsewhere when the name they miss is a Service of the cluster.
var ownResolverRow = Row{
	Name: RuleOwnResolver,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeOwnResolver}},
	Link:   LinkSelf,
	Effect: Side{Kind: kube.KindPod, Modes: podFailures, Signal: SignalDNS},
	Prior:  0.85, Inside: true,
}

// resolverModes is ModeOwnResolver for a pod, or a container of one, with
// such settings and such a failure.
func (v *view) resolverModes(effect inventory.EntityID) []detection.Mode {
	id, ok := v.podOf(effect)
	if !ok {
		return nil
	}
	pod, _ := v.s.Model.Entity(id)
	resolver := attrText(pod, kube.AttrOwnResolver)
	if resolver == "" || v.asksClusterDNS(resolver) {
		return nil
	}
	text := v.errorText(effect)
	if hasSignal(SignalDNS, text) && v.namesOtherService(text, id) {
		return []detection.Mode{ModeOwnResolver}
	}
	if notConnected.MatchString(text) && v.aloneWithResolver(pod) &&
		v.failedFromStart(pod) {
		return []detection.Mode{ModeOwnResolverUnnamed}
	}
	return nil
}

// notConnected are the words of a client that never got a connection and
// does not say to what. A refused or timed out address is left out: its
// name was found.
var notConnected = regexp.MustCompile(`(?i)\bclient (?:is )?not connected\b|` +
	`\bcommunications link failure\b`)

// aloneWithResolver reports a pod whose settings name DNS servers of
// their own that no Ready pod of the cluster lives with.
func (v *view) aloneWithResolver(pod inventory.Entity) bool {
	resolver := attrText(pod, kube.AttrOwnResolver)
	if !strings.HasPrefix(resolver, "dnsPolicy None, ") {
		return false
	}
	for _, id := range v.s.Model.Entities(kube.KindPod) {
		if id == pod.ID {
			continue
		}
		other, _ := v.s.Model.Entity(id)
		ready, _ := other.Attribute(kube.AttrReady)
		if up, _ := ready.Value.AsBool(); up &&
			attrText(other, kube.AttrOwnResolver) == resolver {
			return false
		}
	}
	return true
}

// namesOtherService reports whether the text names a Service of the pod's
// namespace that does not serve from the pod: its own workload's name,
// often the same word, is in most errors.
func (v *view) namesOtherService(text string, pod inventory.EntityID) bool {
	words := hostWords(text)
	own := v.servicesSelecting(pod)
	for _, name := range v.serviceNames(pod.Namespace) {
		service := inventory.CoreID(kube.KindService, pod.Namespace, name)
		if slices.Contains(words, name) && !slices.Contains(own, service) {
			return true
		}
	}
	return false
}

// ownSettingCause reports a workload blamed for a setting that decides
// where calls go or whether anything answers them, or a store that says
// itself that it refuses: a call that fails is what that causes.
func ownSettingCause(c *candidate) bool {
	mode := c.bestMatch().match.causeMode
	return mode.Within(ModeOwnResolver) ||
		mode.Within(ModeCallsUnservedPort) ||
		mode.Within(ModeBackendAtZero) || mode.Within(ModeStoreRefuses)
}

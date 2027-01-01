package explain

import (
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// networkAgentWords are the parts of SignalNodeAgent about the pod's
// network, in lower-case text: the network plugin did not set it up.
var networkAgentWords = regexp.MustCompile(`network plugin is not ready|` +
	`networkpluginnotready|cni plugin not initialized|` +
	`failed to set ?up (pod )?network for sandbox|` +
	`failed to set ?up sandbox container .*network`)

// cniPluginType is the CNI plugin a sandbox error names: group 1.
var cniPluginType = regexp.MustCompile(`plugin type="([^"]+)"`)

// genericAgentWords are parts of agent and plugin names that say
// nothing of which network plugin they are.
var genericAgentWords = []string{"cni", "node", "plugin", "agent", "ds",
	"kube", "k8s", "daemon", "daemonset", "system", "csi", "driver"}

// runsOtherPlugin reports an agent that cannot be the network plugin a
// pod's error is about: the error names no storage driver but the
// pod's network, and the agent registers a storage driver, or the
// error names a plugin type its DaemonSet's name shares no word with.
func (v *view) runsOtherPlugin(agent, effect inventory.EntityID) bool {
	text := strings.ToLower(v.agentErrorText(effect))
	if v.driverIn(effect) != "" || !networkAgentWords.MatchString(text) {
		return false
	}
	if e, ok := v.s.Model.Entity(agent); ok &&
		attrText(e, kube.AttrDriverNames) != "" {
		return true
	}
	plugin := firstNameIn(text, cniPluginType)
	if plugin == "" {
		return false
	}
	owner := rootcause.TopOwner(v.s.Model, agent)
	return !sharesNameWord(owner.Name, plugin)
}

// sharesNameWord reports two names with a word in common, generic
// words left out: "calico-node" and "calico".
func sharesNameWord(a, b string) bool {
	words := nameWords(b)
	for _, word := range nameWords(a) {
		if slices.Contains(words, word) {
			return true
		}
	}
	return false
}

func nameWords(name string) []string {
	var out []string
	for _, word := range strings.FieldsFunc(strings.ToLower(name),
		func(r rune) bool {
			return r == '-' || r == '_' || r == '.' || r == '/'
		}) {
		if !slices.Contains(genericAgentWords, word) {
			out = append(out, word)
		}
	}
	return out
}

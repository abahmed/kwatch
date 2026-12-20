package scope

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/labels"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Scope decides which findings people want to hear about: the configured
// namespaces and reasons, the namespace label selector, and silence rules.
// It is immutable after construction and safe for concurrent use.
type Scope struct {
	allowedNamespaces   set
	forbiddenNamespaces set
	allowedReasons      set
	forbiddenReasons    set
	selector            labels.Selector
	// unknown times the namespaces the selector cannot see (set with
	// the selector; see namespace_unknown.go).
	unknown     *unknownNamespaces
	silences    []silence
	maintenance bool
	now         func() time.Time
}

// New compiles the scope policy. An invalid selector or pattern is a
// configuration error rather than a silently wider scope.
func New(
	scope config.ScopeRuntime, rules []config.SilenceRule,
	maintenance bool, now func() time.Time,
) (*Scope, error) {
	s := &Scope{
		allowedNamespaces:   newSet(scope.AllowedNamespaces()),
		forbiddenNamespaces: newSet(scope.ForbiddenNamespaces()),
		allowedReasons:      newSet(scope.AllowedReasons()),
		forbiddenReasons:    newSet(scope.ForbiddenReasons()),
		maintenance:         maintenance,
		now:                 now,
	}
	if raw := scope.NamespaceSelector(); raw != "" {
		selector, err := labels.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("namespace selector: %w", err)
		}
		s.selector = selector
		s.unknown = newUnknownNamespaces()
	}
	for i, rule := range rules {
		compiled, err := compileSilence(rule)
		if err != nil {
			return nil, fmt.Errorf("silence %d: %w", i, err)
		}
		s.silences = append(s.silences, compiled)
	}
	return s, nil
}

// Allows reports whether a finding is in scope and not silenced. model
// supplies namespace labels for the selector.
func (s *Scope) Allows(model inventory.Reader, sig detection.Finding) bool {
	if s == nil {
		return true
	}
	return s.namespaceAllowed(model, sig.Entity.Namespace) &&
		s.findingAllowed(model, sig)
}

// findingAllowed is Allows without the namespace rules: the reasons,
// maintenance and silences.
func (s *Scope) findingAllowed(
	model inventory.Reader, sig detection.Finding,
) bool {
	return !s.ruleHolds(sig) && !s.underMaintenance(model, sig.Entity)
}

// ruleHolds reports a finding the reasons or a silence keep out of
// scope, whatever its maintenance.
func (s *Scope) ruleHolds(sig detection.Finding) bool {
	if !s.allowedReasons.allows(sig.Reason) ||
		s.forbiddenReasons.has(sig.Reason) {
		return true
	}
	for _, rule := range s.silences {
		if rule.matches(sig) {
			return true
		}
	}
	return false
}

// namespaceAllowed keeps cluster-scoped findings: a node or storage class
// failure affects every namespace. The label selector only judges a
// Namespace the model holds. One it does not hold has unknown labels,
// not "no labels": the decision is held, then let in (see
// NamespaceHold), never taken against labels nobody read.
func (s *Scope) namespaceAllowed(
	model inventory.Reader, namespace string,
) bool {
	if namespace == "" {
		return true
	}
	if !s.listed(namespace) {
		return false
	}
	if s.selector == nil {
		return true
	}
	set, known := namespaceLabels(model, namespace)
	if !known {
		return s.unknown.allow(namespace, s.now, true)
	}
	s.unknown.seen(namespace)
	return s.selector.Matches(set)
}

// listed reports a namespace the allowed and forbidden lists let in.
func (s *Scope) listed(namespace string) bool {
	return s.allowedNamespaces.allows(namespace) &&
		!s.forbiddenNamespaces.has(namespace)
}

// namespaceLabels reads the labels of a Namespace, and whether the model
// holds it at all. A Namespace without labels is known and has none.
func namespaceLabels(
	model inventory.Reader, namespace string,
) (labels.Set, bool) {
	id := inventory.CoreID(kube.KindNamespace, "", namespace)
	if model == nil || !model.Exists(id) {
		return nil, false
	}
	attribute, ok := model.Attribute(id, kube.AttrLabels)
	if !ok {
		return labels.Set{}, true
	}
	set, err := labels.ConvertSelectorToLabelsMap(attribute.Value.AsText())
	if err != nil {
		return labels.Set{}, true
	}
	return set, true
}

// silence matches a finding when every field the rule sets matches. A rule
// that sets no field matches nothing; otherwise it would silence everything.
type silence struct {
	empty             bool
	namespaces        set
	reasons           set
	podNames          []*regexp.Regexp
	containerNames    set
	containerMessages []string
	eventMessages     []string
	nodeReasons       set
	nodeMessages      []string
}

func compileSilence(rule config.SilenceRule) (silence, error) {
	out := silence{
		empty:             rule.IsEmpty(),
		namespaces:        newSet(rule.Namespaces),
		reasons:           newSet(rule.Reasons),
		containerNames:    newSet(rule.ContainerNames),
		containerMessages: rule.ContainerMessages,
		eventMessages:     rule.EventMessages,
		nodeReasons:       newSet(rule.NodeReasons),
		nodeMessages:      rule.NodeMessages,
	}
	for _, pattern := range rule.PodNamePatterns {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return silence{}, fmt.Errorf("pod name pattern %q: %w",
				pattern, err)
		}
		out.podNames = append(out.podNames, re)
	}
	return out, nil
}

func (r silence) matches(sig detection.Finding) bool {
	if r.empty {
		return false
	}
	id := sig.Entity
	pod, container := podAndContainer(id)
	onNode := id.Kind == kube.KindNode
	text := findingText(sig)
	return r.namespaces.allows(id.Namespace) &&
		r.reasons.allows(sig.Reason) &&
		(len(r.podNames) == 0 || (pod != "" && anyRegex(r.podNames, pod))) &&
		r.containerNames.allows(container) &&
		(len(r.containerMessages) == 0 ||
			(pod != "" && containsAny(text, r.containerMessages))) &&
		(len(r.eventMessages) == 0 || containsAny(text, r.eventMessages)) &&
		(r.nodeReasons.empty() || (onNode && r.nodeReasons.has(sig.Reason))) &&
		(len(r.nodeMessages) == 0 ||
			(onNode && containsAny(text, r.nodeMessages)))
}

// podAndContainer names the pod and container a finding is about.
func podAndContainer(id inventory.EntityID) (string, string) {
	switch id.Kind {
	case kube.KindPod:
		return id.Name, ""
	case kube.KindContainer:
		pod, container, _ := strings.Cut(id.Name, "/")
		return pod, container
	default:
		return "", ""
	}
}

// findingText is what message matchers search: the summary and evidence.
func findingText(sig detection.Finding) string {
	parts := []string{sig.Summary}
	for _, evidence := range sig.Evidence {
		parts = append(parts, evidence.Value)
	}
	return strings.Join(parts, "\n")
}

func anyRegex(patterns []*regexp.Regexp, value string) bool {
	for _, re := range patterns {
		if re.MatchString(value) {
			return true
		}
	}
	return false
}

func containsAny(value string, candidates []string) bool {
	for _, candidate := range candidates {
		if candidate != "" && strings.Contains(value, candidate) {
			return true
		}
	}
	return false
}

// set is a string set where an empty set places no constraint.
type set map[string]struct{}

func newSet(values []string) set {
	out := make(set, len(values))
	for _, value := range values {
		out[value] = struct{}{}
	}
	return out
}

func (s set) empty() bool { return len(s) == 0 }

func (s set) has(value string) bool {
	_, ok := s[value]
	return ok
}

// allows is true when the set is unconstrained or contains value.
func (s set) allows(value string) bool { return s.empty() || s.has(value) }

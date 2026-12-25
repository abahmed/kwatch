package kube

import (
	"slices"
	"strings"
)

// linkerdSelector and ciliumSelector are label selectors as the policy
// objects write them.
type linkerdSelector struct {
	MatchLabels      map[string]string `json:"matchLabels"`
	MatchExpressions []selectorExpr    `json:"matchExpressions"`
}

type ciliumSelector linkerdSelector

type selectorExpr struct {
	Key      string   `json:"key"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}

// labelLookup answers one selector key for a pod; unknown says kwatch
// cannot tell what the key holds.
type labelLookup func(key string) (value string, has, unknown bool)

func (s *linkerdSelector) matches(labels map[string]string) tri {
	if s == nil {
		return triUnknown
	}
	return matchSelector(s.MatchLabels, s.MatchExpressions,
		func(key string) (string, bool, bool) {
			v, ok := labels[key]
			return v, ok, false
		})
}

func matchSelector(
	labels map[string]string, exprs []selectorExpr, look labelLookup,
) tri {
	out := triYes
	for key, want := range labels {
		out = andTri(out, matchExpr(selectorExpr{Key: key, Operator: "In",
			Values: []string{want}}, look))
	}
	for _, e := range exprs {
		out = andTri(out, matchExpr(e, look))
	}
	return out
}

func matchExpr(e selectorExpr, look labelLookup) tri {
	value, has, unknown := look(e.Key)
	if unknown {
		return triUnknown
	}
	switch e.Operator {
	case "In":
		return triOf(has && slices.Contains(e.Values, value))
	case "NotIn":
		return triOf(!has || !slices.Contains(e.Values, value))
	case "Exists":
		return triOf(has)
	case "DoesNotExist":
		return triOf(!has)
	}
	return triUnknown
}

// Cilium's label keys for what is not a pod label.
const (
	ciliumNSKey      = "io.kubernetes.pod.namespace"
	ciliumAccountKey = "io.cilium.k8s.policy.serviceaccount"
	ciliumNSLabels   = "io.cilium.k8s.namespace.labels."
)

// matches judges a Cilium endpoint selector against pod. In a namespaced
// policy a selector that does not name a namespace means its own.
func (s *ciliumSelector) matches(pod meshPod, namespace string) tri {
	if s == nil {
		return triNo
	}
	named, reserved := false, false
	look := func(key string) (string, bool, bool) {
		key = strings.TrimPrefix(strings.TrimPrefix(key, "k8s:"), "any:")
		switch {
		case key == ciliumNSKey:
			named = true
			return pod.id.Namespace, true, false
		case key == ciliumAccountKey:
			return pod.account, true, false
		case strings.HasPrefix(key, ciliumNSLabels):
			named = true
			v, ok := pod.nsLabels[strings.TrimPrefix(key, ciliumNSLabels)]
			return v, ok, namespace != ""
		case strings.Contains(key, ":") ||
			strings.HasPrefix(key, "io.cilium."):
			// An identity that is no pod label.
			reserved = true
			return "", false, true
		}
		v, ok := pod.labels[key]
		return v, ok, false
	}
	out := matchSelector(s.MatchLabels, s.MatchExpressions, look)
	if namespace != "" && !named && !reserved {
		out = andTri(out, triOf(pod.id.Namespace == namespace))
	}
	return out
}

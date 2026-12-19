package kube

import (
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A Refusal says how a tool's policy objects show in the error of a
// create the API server refused: the webhook they run in names itself,
// and the text names the policy that denied. The named object is the
// cause.
type Refusal struct {
	// Webhook is a lower-case part of the name of the tool's admission
	// webhook, which the error quotes: `admission webhook "x" denied`.
	Webhook string
	// Group is the API group of the policy objects.
	Group string
	// Kinds are the kinds of the policy objects, lower-cased.
	Kinds []inventory.Kind
	// KindsFrom is the kind of objects whose names are the policy
	// kinds, for a tool that makes one kind per template. Unset when
	// Kinds lists them.
	KindsFrom inventory.Kind
	// Named finds the policy names in lower-case text: group 1 of each
	// match. A name is checked against the model, so a loose pattern
	// can only name an object that exists.
	Named []*regexp.Regexp
}

// RefusalGroups are the API groups of the policy objects of every tool
// that has Refusals.
func RefusalGroups() []string {
	var out []string
	for _, tool := range Tools {
		for _, r := range tool.Refusals {
			if !slices.Contains(out, r.Group) {
				out = append(out, r.Group)
			}
		}
	}
	return out
}

// DeniedPolicies are the policy objects a refusal's text names, when it
// quotes the tool's webhook. A policy of a namespace applies only
// there, so only policies of the namespace of the refused creates, and
// cluster-scoped ones, are named.
func DeniedPolicies(
	model inventory.Reader, text, namespace string,
) []inventory.EntityID {
	text = strings.ToLower(text)
	var out []inventory.EntityID
	for _, tool := range Tools {
		for _, r := range tool.Refusals {
			out = append(out, r.denied(model, text, namespace)...)
		}
	}
	return out
}

// denied are the objects of r that the lower-case text names.
func (r Refusal) denied(
	model inventory.Reader, text, namespace string,
) []inventory.EntityID {
	if !strings.Contains(text, r.Webhook) {
		return nil
	}
	var names []string
	for _, pattern := range r.Named {
		for _, m := range pattern.FindAllStringSubmatch(text, -1) {
			names = append(names, m[1])
		}
	}
	var out []inventory.EntityID
	for _, kind := range r.kinds(model) {
		for _, id := range model.Entities(kind) {
			if id.Group == r.Group && slices.Contains(names, id.Name) &&
				(id.Namespace == "" || id.Namespace == namespace) {
				out = append(out, id)
			}
		}
	}
	return out
}

// kinds are the kinds of the policy objects: listed, or named by the
// objects of KindsFrom (a Gatekeeper constraint's kind is its
// template's name).
func (r Refusal) kinds(model inventory.Reader) []inventory.Kind {
	if r.KindsFrom == "" {
		return r.Kinds
	}
	var out []inventory.Kind
	for _, id := range model.Entities(r.KindsFrom) {
		out = append(out, KindFor(id.Name))
	}
	return out
}

package compose

import "github.com/abahmed/kwatch/internal/rootcause/explain"

// The words and category of the causes written as an explain.Rule come
// with the rule. A rule needs an entry of its own in this package only
// when its message says more than one clause.
func init() {
	for _, rule := range explain.Rules() {
		if rule.Says != "" {
			causeWords[rule.Name] = causeWording{
				words: rule.Says, own: rule.Own}
		}
		if rule.About != "" {
			causeCategories[rule.Name] = rule.About
		}
	}
}

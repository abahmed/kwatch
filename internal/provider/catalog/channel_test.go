package catalog

import "testing"

func TestChannelNameSaysItsProvider(t *testing.T) {
	for name, want := range map[string][2]string{
		"slack":            {"slack", ""},
		"Slack/customer-a": {"slack", "customer-a"},
		"pagerduty/ops":    {"pagerduty", "ops"},
	} {
		if TypeOf(name) != want[0] || LabelOf(name) != want[1] {
			t.Errorf("%s: got %s and %s", name, TypeOf(name), LabelOf(name))
		}
	}
	if !PagesPerson("pagerduty/ops") || PagesPerson("slack/ops") {
		t.Error("a labelled channel must page as its provider does")
	}
}

func TestValidChannel(t *testing.T) {
	for name, want := range map[string]bool{
		"slack": true, "slack/a": true, "slack/customer-a": true,
		"slack/": false, "slack/Team B": false, "slack/a/b": false,
		"slack/-a": false,
	} {
		if ValidChannel(name) != want {
			t.Errorf("ValidChannel(%q) = %v", name, !want)
		}
	}
}

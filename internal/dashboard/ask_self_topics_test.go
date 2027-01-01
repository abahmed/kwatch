package dashboard

import (
	"strings"
	"testing"
)

// Every exact topic about kwatch has an answer of its own, and none of
// them names an amount of money.
func TestSelfTopicsAnswer(t *testing.T) {
	for topic, want := range map[string]string{
		"self_health": "kwatch is running", "self_acts": "never restarts",
		"self_what": "what is wrong and why", "self_install": "This is kwatch",
		"self_licence": "no credit card", "self_privacy": "your own alert",
		"self_keeps": "7 days", "self_clusters": "One kwatch watches one",
		"self_works_with": "Argo CD", "self_dashboard": "8061",
		"self_decides": "evidence", "self_chat": "not a person",
		"self_settings": "Helm chart", "alert_mute": "maintenance-until",
		"alert_where": "\"alert\"", "alert_watch": "by itself",
		"alert_missing": "test-alert", "alert_many": "one message per",
		"alert_meaning": "real", "alert_list": "",
	} {
		got := askQuestion(t, askServer(t, onTopic(topic, "other")),
			"tell me about it").Answer
		if got == "" || !strings.Contains(got, want) {
			t.Errorf("%s: got %q, want %q in it", topic, got, want)
		}
		if strings.Contains(got, "$") {
			t.Errorf("%s names an amount: %q", topic, got)
		}
	}
}

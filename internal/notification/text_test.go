package notification

import "testing"

func TestTextRendersPlainSentences(t *testing.T) {
	cases := map[string]struct {
		m    Message
		want string
	}{
		"note wins": {
			Message{Status: StatusCritical, Title: "service-a is down",
				Note: "🔴 service-a is down in shop. It crashed."},
			"🔴 service-a is down in shop. It crashed.",
		},
		"title only": {
			Message{Status: StatusCritical, Title: "service-a is down"},
			"🔴 service-a is down",
		},
		"no status marker": {
			Message{Title: "plain"}, "plain",
		},
		"marker field wins over status": {
			Message{Status: StatusFlapping, Marker: MarkerPage,
				Title: "service-a keeps failing"},
			"🔴 service-a keeps failing",
		},
		"low status": {
			Message{Status: StatusLow, Title: "service-a is slow"},
			"🟡 service-a is slow",
		},
		"story lines": {
			Message{Status: StatusWarning, Title: "t",
				Lines: []string{"one", "two."}},
			"🟠 t. one. two.",
		},
		"no labelled sections": {
			Message{Status: StatusResolved, Title: "t",
				Confidence: "high", Output: []string{"boom"},
				Timeline: []string{"12:00 started"}},
			"✅ t",
		},
		"first step with its command": {
			Message{Title: "service-a is down", Steps: []Step{
				{Text: "Restart it.", Command: "kubectl rollout restart"},
				{Text: "look"},
			}},
			"service-a is down. Restart it: kubectl rollout restart",
		},
		"step without command": {
			Message{Title: "t", Steps: []Step{{Text: "look"}}},
			"t. look.",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := Text(c.m); got != c.want {
				t.Fatalf("Text =\n%q\nwant\n%q", got, c.want)
			}
		})
	}
}

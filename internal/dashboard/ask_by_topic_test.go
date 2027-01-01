package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/question"
)

func onTopic(topic, kind string) fixedReader {
	return fixedReader{question.Kind{Name: kind, Lead: .9, Topic: topic,
		TopicLead: .9}}
}

func TestAskAnswersTheTopic(t *testing.T) {
	for _, c := range []struct{ topic, kind, q, want string }{
		{"recovered", "problems", "is it over", "Still open. api in shop"},
		{"recovered", "problems", "is web fine again",
			"Nothing is open now for shop/web."},
		{"dns", "problems", "names do not work in there",
			"No open problem mentions DNS. api in shop"},
		{"kwatch_self", "other", "in what way is it unlike prometheus",
			"kwatch reads the cluster itself"},
		{"kwatch_self", "other", "for how many days do you hold on to it",
			"kwatch keeps issues and releases for 7 days"},
		{"explain", "other", "the boss saw oomkilled on a slide",
			"OOMKilled means the container was killed"},
		{"dns", "problems", "dns is failing in there, tell me the cause",
			"No open problem mentions DNS. "},
		{"config_changed", "changes", "did the settings get edited",
			"kwatch saw no ConfigMap or Secret edited."},
		{"volume", "state", "is the storage attached",
			"kwatch sees no volume claim in"},
		{"dns", "problems", "does web find its neighbours",
			"No open problem of shop/web mentions DNS, and nothing else " +
				"of it is open. "},
		{"cost", "other", "the bill went up, who eats the cpu",
			"kwatch does not read costs. "},
		{"who", "changes", "who touched web",
			"kwatch does not read who made a change. shop/web is in"},
		{"do_it", "other", "press the button and make it good",
			"kwatch only reads the cluster and changes nothing in it"},
		{"rollback", "fix", "put the old web back please",
			"To go back to the previous version: kubectl rollout undo " +
				"deployment/web -n shop."},
		{"restarts", "problems", "how often did it start again",
			"kwatch sees no container that restarted."},
		{"netpol", "state", "who may talk to who",
			"kwatch sees no network policy in the cluster."},
		{"limits", "state", "how much may web take",
			"shop/web: container"},
		{"cost", "other", "what do we pay for web",
			"kwatch does not read costs."},
		{"security", "problems", "did someone break in",
			"kwatch does not look for attacks or vulnerable images, and does " +
				"not list which containers run as root. No container of the " +
				"cluster runs privileged. api in"},
	} {
		got := askQuestion(t, askServer(t, onTopic(c.topic, c.kind)), c.q)
		if !strings.HasPrefix(got.Answer, c.want) {
			t.Errorf("%s %q: %q, want %q", c.topic, c.q, got.Answer, c.want)
		}
	}
}

func TestAskLeavesAnUncertainTopicToTheKind(t *testing.T) {
	kind := question.Kind{Name: "problems", Lead: .9, Topic: "cost",
		TopicLead: .01}
	got := askQuestion(t, askServer(t, fixedReader{kind}), "what is wrong")
	if !strings.HasPrefix(got.Answer, "api in shop") {
		t.Errorf("got %q", got.Answer)
	}
}

// A time with nothing recorded must not read as "no problem is open" while
// one is.
func TestAskDoesNotHideWhatIsOpenNow(t *testing.T) {
	s := askServer(t, onTopic("fix", "fix"))
	got := askQuestion(t, s, "on call since 3 January, where do i start")
	if strings.Contains(got.Answer, "No problem is open") {
		t.Errorf("hides the open problem: %q", got.Answer)
	}
	if !strings.Contains(got.Answer, "This is open now; kwatch recorded") {
		t.Errorf("does not say that it is about now: %q", got.Answer)
	}
}

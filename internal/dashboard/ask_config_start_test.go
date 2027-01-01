package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestAskTellsTheMissingDetail(t *testing.T) {
	for _, c := range []struct{ topic, kind, q, want string }{
		{"explain", "other", "difference between a node and a pod",
			"that runs pods. A pod is the smallest"},
		{"exposed", "state", "anything open to the world",
			"No Service is of type LoadBalancer or NodePort"},
		{"alert_many", "other", "two pages, one trouble",
			"Open now: "},
		{"self_licence", "other", "where do i put my license key",
			"License menu"},
		{"plain_summary", "problems", "tell my boss",
			"In plain words: api in shop"},
		{"config_changed", "changes", "does web need a restart for that",
			"without a restart"},
	} {
		got := askQuestion(t, askServer(t, onTopic(c.topic, c.kind)), c.q)
		if !strings.Contains(got.Answer, c.want) {
			t.Errorf("%s %q: %q, want %q", c.topic, c.q, got.Answer, c.want)
		}
	}
}

func TestAskTellsPastNodeProblems(t *testing.T) {
	s := nodeServer(t, "")
	s.SetQuestions(onTopic("node_state", "state"))
	wantAnswer(t, askQuestion(t, s, "did a machine drop out"),
		"kwatch recorded no node problem")
}

// A file or variable read once at the start needs a restart; the answer
// names which.
func TestAskTellsWhichConfigNeedsARestart(t *testing.T) {
	s := liveServer(t, "changes", "web", nil, logRun{}, logRun{})
	tm := askModel(t)
	tm.observe(inventory.CoreID(kube.KindPod, "shop", "web-1-x"),
		map[string]inventory.Value{kube.AttrFrozenConfig: inventory.Text(
			"configmap/web-config,secret/web-token")})
	s.SetModel(tm.m)
	s.SetQuestions(onTopic("config_changed", "changes"))
	wantAnswer(t, askQuestion(t, s, "does web need a restart for that"),
		"an edit needs a restart: configmap web-config, secret web-token")
}

// A log line that only names a registry is no failed image pull.
func TestAskTakesNoRegistryWordForAnImagePull(t *testing.T) {
	told := complaintOf["image_pull"].told
	for text, want := range map[string]bool{
		"its node and registry are healthy and unchanged": false,
		"registry/rest/storage.go started":                false,
		"registry answered 401 unauthorized":              true,
		"failed to pull the image":                        true,
		"imagepullbackoff":                                true,
	} {
		if told.MatchString(text) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
}

func TestAskPicksWhatToFixFirst(t *testing.T) {
	s := askServer(t, sure("fix"))
	wantAnswer(t, askQuestion(t, s, "which do i fix first, web or api"),
		"Start with shop/api, the only one with an open problem. ")
	wantAnswer(t, askQuestion(t, s, "which do i fix first, web or cache"),
		"No problem is open for shop/web, data/cache.")
}

func TestAskSaysItReadsNoRoles(t *testing.T) {
	s := askServer(t, onTopic("permission", "problems"))
	wantAnswer(t, askQuestion(t, s, "who can get at web"),
		"kwatch does not read who may do what")
}

// A fact about the cluster stands beside the reply, never in its place.
func TestAskShowsAClusterFactUnderTheReply(t *testing.T) {
	reader := func(near float64) fixedReader {
		k := onTopic("security", "problems").kind
		k.Fact, k.FactNear = "c_exec_trail", near
		return fixedReader{k}
	}
	const q = "did someone open a shell in web"
	near := askQuestion(t, askServer(t, reader(.5)), q)
	far := askQuestion(t, askServer(t, reader(.3)), q)
	if near.More != moreFacts["c_exec_trail"] || far.More != "" {
		t.Errorf("more: %q and %q", near.More, far.More)
	}
	if near.Answer != far.Answer {
		t.Errorf("the reply changed: %q", near.Answer)
	}
}

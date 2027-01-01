package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/question"
)

func TestAskClusterRolloutNamesWhatIsNotFinished(t *testing.T) {
	r := fixedReader{question.Kind{Name: "changes", Lead: 1,
		Topic: "rollout", TopicLead: 1}}
	got := askQuestion(t, askServer(t, r), "did the rollout finish")
	if !strings.Contains(got.Answer, "ot finished: ") &&
		!strings.Contains(got.Answer, "No rollout is unfinished") ||
		strings.Contains(got.Answer, "workloads in the cluster,") {
		t.Errorf("got %q", got.Answer)
	}
}

func TestAskAnEmptyPeriodTellsWhatIsOpenNow(t *testing.T) {
	r := fixedReader{question.Kind{Name: "problems", Lead: 1,
		Topic: "open", TopicLead: 1}}
	got := askQuestion(t, askServer(t, r), "what broke between 1am and 2am")
	if strings.Contains(got.Answer, "kwatch holds no issue") &&
		!strings.Contains(got.Answer, "pen now: ") &&
		!strings.Contains(got.Answer, "problems are open") {
		t.Errorf("got %q", got.Answer)
	}
	t.Log(got.Answer)
}

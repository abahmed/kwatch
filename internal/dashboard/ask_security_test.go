package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/question"
)

func TestAskSecurityTellsWhatIsReadAndWhatIsNot(t *testing.T) {
	r := fixedReader{question.Kind{Name: "problems", Lead: 1,
		Topic: "security", TopicLead: 1}}
	got := askQuestion(t, askServer(t, r), "what is running as root")
	if !strings.Contains(got.Answer, "does not look for attacks") ||
		!strings.Contains(got.Answer, "rivileged") {
		t.Errorf("got %q", got.Answer)
	}
}

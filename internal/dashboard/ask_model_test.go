package dashboard

import (
	"os"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/question"
)

// TestAskWithModel prints the answers of the real model over the fixture
// cluster. It needs the model file, which is not in the repository.
func TestAskWithModel(t *testing.T) {
	path := os.Getenv("KWATCH_QUESTION_MODEL")
	if path == "" {
		t.Skip("KWATCH_QUESTION_MODEL is not set")
	}
	r, err := question.Open(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	s := askServer(t, r)
	for _, q := range []string{
		"is anything broken?",
		"why is api crashing",
		"is web ok",
		"what broke yesterday",
		"did the payments api have problems this week",
		"what changed today",
		"did someone deploy web yesterday?",
		"who is affected by the api problem",
		"how do I fix api",
		"show me the logs of api",
		"how many replicas does api have",
		"how much memory is api using",
		"since when is api down",
		"is billing-worker ok",
		"restart api for me",
		"will it crash again tonight",
		"what's the weather like",
		"anything wrong in shop",
		"api??",
		"whats up with teh api",
		"any problems in the last 2 hours",
		"what is the root cause",
		"is the payments api ok",
		"which image is web running",
		"did anything restart",
		"who got paged",
		"how long has api been broken",
		"what happened around 2pm",
		"is the database fine",
		"show me the errors",
		"what did we ship last week",
		"is it safe to deploy now",
		"any problems this week",
		"whats up with teh paymnts-api",
		"show me the logs of paymnts-api",
		"did cache break on monday",
		"delete the api pod",
		"scale web to 5",
		"who was told",
		"who got paged",
	} {
		start := time.Now()
		got := askQuestion(t, s, q)
		t.Logf("Q: %s\nC: %s\nA: %s\n   [%s %s sure=%v links=%d %v]",
			q, got.Command, got.Answer,
			got.Kind, got.Period, got.Sure, len(got.Links),
			time.Since(start).Round(time.Millisecond))
	}
}
